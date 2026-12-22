package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saeedafri/sms-be/internal/domain/compliance"
)

// SenderID is a registered sending identity. The channel-specific fields are
// pointers because the contract makes them null for channels that do not use
// them — an SMS sender has no WhatsApp business account.
type SenderID struct {
	ID              uuid.UUID
	Header          string
	Channel         string
	Country         string
	Status          string
	RejectionReason *string
	ExternalID      *string
	WabaID          *string
	DisplayName     *string
	PhoneNumber     *string
	EmailDomain     *string
	FromAddress     *string
	FromName        *string
	CallerIDNumber  *string
	VoiceCode       *string
	VoiceVerified   bool
	VoiceCodeSentAt *time.Time
	CreatedAt       time.Time

	// RcsAgentID is the customer's own brand identity this header sends under.
	// Null on an RCS sender registered before agents existed, which still
	// sends under the deployment-wide identity during the migration.
	RcsAgentID *uuid.UUID

	// QualityRating and MessagingTier are assigned by WhatsApp, not by us, and
	// stay nil for every other channel and for an account Meta has not yet
	// rated. See db/migrations/00022_sender_wa_quality.sql.
	QualityRating *string
	MessagingTier *int32

	// WhatsApp is a WhatsApp sender's connection facts; nil on every other
	// channel.
	WhatsApp *WhatsAppFacts

	// MailFromDomain is an email sender's custom MAIL FROM domain, and
	// EmailCheckedAt when its identity was last read from the provider.
	MailFromDomain *string
	EmailCheckedAt *time.Time

	// DNSRecords is populated for email senders only. The contract declares it
	// on SenderId, and the onboarding screen shows one row per record with its
	// own state, so it is loaded alongside rather than behind a second call the
	// frontend would have to know to make.
	DNSRecords []SenderDNSRecord
}

// SenderDNSRecord is one DNS record an email sender must publish.
type SenderDNSRecord struct {
	Type   string
	Host   string
	Value  string
	Status string
	// DNSType is the record as DNS knows it: CNAME, TXT or MX. Nil on rows
	// written before it was recorded.
	DNSType       *string
	Priority      *int
	Required      bool
	LastCheckedAt *time.Time
}

// LoadSenderDNSRecords attaches DNS records to the senders that have them.
//
// One query for the whole set rather than one per sender: the senders list is
// short but this is on a page load, and a per-row query is the shape that turns
// into an N+1 the moment a customer has twenty senders.
func LoadSenderDNSRecords(ctx context.Context, tx pgx.Tx, senders []SenderID) error {
	ids := make([]uuid.UUID, 0, len(senders))
	for _, sender := range senders {
		if sender.Channel == "EMAIL" {
			ids = append(ids, sender.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `
		SELECT sender_id, record_type, host, value, status, dns_type, priority, required,
		       last_checked_at
		FROM sender_dns_records WHERE sender_id = ANY($1)
		ORDER BY sender_id, position, record_type, host`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	bySender := map[uuid.UUID][]SenderDNSRecord{}
	for rows.Next() {
		var senderID uuid.UUID
		var record SenderDNSRecord
		if err := rows.Scan(&senderID, &record.Type, &record.Host,
			&record.Value, &record.Status, &record.DNSType, &record.Priority, &record.Required,
			&record.LastCheckedAt); err != nil {
			return err
		}
		bySender[senderID] = append(bySender[senderID], record)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range senders {
		if records, ok := bySender[senders[i].ID]; ok {
			senders[i].DNSRecords = records
		}
	}
	return nil
}

const senderColumns = `id, header, channel, country, status, rejection_reason,
	external_id, waba_id, display_name, phone_number, email_domain, from_address,
	from_name, caller_id_number, voice_code, voice_verified, created_at,
	quality_rating, messaging_tier, rcs_agent_id, mail_from_domain, email_checked_at`

func scanSender(row pgx.Row) (SenderID, error) {
	var s SenderID
	err := row.Scan(&s.ID, &s.Header, &s.Channel, &s.Country, &s.Status,
		&s.RejectionReason, &s.ExternalID, &s.WabaID, &s.DisplayName, &s.PhoneNumber,
		&s.EmailDomain, &s.FromAddress, &s.FromName, &s.CallerIDNumber,
		&s.VoiceCode, &s.VoiceVerified, &s.CreatedAt,
		&s.QualityRating, &s.MessagingTier, &s.RcsAgentID, &s.MailFromDomain, &s.EmailCheckedAt)
	return s, err
}

// ApprovedSMSHeader returns the tenant's own spelling of an approved SMS
// sender header, matched without regard to case.
func ApprovedSMSHeader(ctx context.Context, pool *pgxpool.Pool, id Identity, header string) (string, bool, error) {
	var stored string
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT header FROM sender_ids
			WHERE tenant_id = $2 AND channel = 'SMS' AND status = 'approved' AND upper(header) = upper($1)
			ORDER BY header = $1 DESC, created_at LIMIT 1`,
			header, id.TenantID).Scan(&stored)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("store: approved sms header: %w", err)
	}
	return stored, true, nil
}

func ListSenderIDs(ctx context.Context, pool *pgxpool.Pool, id Identity,
	filter CatalogueFilter) ([]SenderID, int, error) {

	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	offset := pageOffset(filter.Page, limit)
	// Searched across header and display name, because an operator looking for
	// "Acme" may be thinking of either.
	const where = `
		WHERE ($1::text IS NULL OR channel = $1)
		  AND ($2::text IS NULL OR status  = $2)
		  AND ($3::text IS NULL OR country = $3)
		  AND ($4::text IS NULL OR header ILIKE '%' || $4 || '%'
		                        OR coalesce(display_name,'') ILIKE '%' || $4 || '%')`

	var out []SenderID
	var total int
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM sender_ids`+where,
			filter.Channel, filter.Status, filter.Country, filter.Search).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx,
			`SELECT `+senderColumns+` FROM sender_ids`+where+`
			 ORDER BY created_at DESC, id DESC
			 LIMIT $5 OFFSET $6`,
			filter.Channel, filter.Status, filter.Country, filter.Search, limit, offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			sender, err := scanSender(rows)
			if err != nil {
				return err
			}
			out = append(out, sender)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		// Closed explicitly before the next query: pgx allows only one active
		// result set per connection, so leaving this open makes the DNS query
		// fail with a "conn busy" that looks nothing like its cause.
		rows.Close()
		if err := LoadSenderDNSRecords(ctx, tx, out); err != nil {
			return err
		}
		return LoadWhatsAppFacts(ctx, tx, out)
	})
	if err != nil {
		return nil, 0, fmt.Errorf("store: list sender ids: %w", err)
	}
	return out, total, nil
}

func GetSenderID(ctx context.Context, pool *pgxpool.Pool, id Identity, senderID uuid.UUID) (SenderID, error) {
	var sender SenderID
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		var err error
		sender, err = scanSender(tx.QueryRow(ctx,
			`SELECT `+senderColumns+` FROM sender_ids WHERE id = $1`, senderID))
		if err != nil {
			return err
		}
		// An email sender's records and a WhatsApp sender's connection are
		// the state every reader of one sender — the send path included —
		// judges it by.
		senders := []SenderID{sender}
		if err := LoadSenderDNSRecords(ctx, tx, senders); err != nil {
			return err
		}
		if err := LoadWhatsAppFacts(ctx, tx, senders); err != nil {
			return err
		}
		sender = senders[0]
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return SenderID{}, ErrNotFound
	}
	if err != nil {
		return SenderID{}, fmt.Errorf("store: get sender id: %w", err)
	}
	return sender, nil
}

func CreateSenderID(ctx context.Context, pool *pgxpool.Pool, id Identity, sender SenderID) (SenderID, error) {
	var created SenderID
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		var err error
		created, err = scanSender(tx.QueryRow(ctx, `
			INSERT INTO sender_ids (tenant_id, header, channel, country,
			    waba_id, display_name, phone_number, email_domain,
			    from_address, from_name, caller_id_number, external_id,
			    rcs_agent_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
			RETURNING `+senderColumns,
			id.TenantID, sender.Header, sender.Channel, sender.Country,
			sender.WabaID, sender.DisplayName, sender.PhoneNumber, sender.EmailDomain,
			sender.FromAddress, sender.FromName, sender.CallerIDNumber,
			// Written verbatim, only ever from client input. Nothing derives or
			// defaults this: a DLT id is issued by DLT, not by us.
			sender.ExternalID,
			// The brand this header sends under. Validated at the edge, because
			// sender_ids_agent_is_rcs would otherwise refuse a non-RCS sender
			// carrying one as a 500 with nothing a customer could act on.
			sender.RcsAgentID))
		if err != nil {
			return err
		}
		// An email sender is not usable until its domain is authenticated. The
		// records to publish come from the provider's identity, built by the
		// caller, and are written in the same transaction as the sender, so
		// the onboarding screen never renders a sender with nowhere to send
		// the customer next.
		if sender.Channel == "EMAIL" && len(sender.DNSRecords) > 0 {
			for position, record := range sender.DNSRecords {
				if _, err = tx.Exec(ctx, `
					INSERT INTO sender_dns_records (tenant_id, sender_id, record_type, host, value,
					    dns_type, priority, required, position)
					VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
					id.TenantID, created.ID, record.Type, record.Host, record.Value,
					record.DNSType, record.Priority, record.Required, position); err != nil {
					return err
				}
			}
			if _, err = tx.Exec(ctx, `UPDATE sender_ids SET mail_from_domain = $2 WHERE id = $1`,
				created.ID, sender.MailFromDomain); err != nil {
				return err
			}
			// Load them onto the sender being returned.
			//
			// `created` was scanned from the INSERT's RETURNING clause, which
			// ran before these records existed, so it carried an empty list.
			// The onboarding screen reads exactly this response to tell the
			// customer which records to publish — so registering an email
			// sender showed them a sender with nothing to do and no way
			// forward, until they happened to reload the page.
			senders := []SenderID{created}
			if err := LoadSenderDNSRecords(ctx, tx, senders); err != nil {
				return err
			}
			created = senders[0]
		}
		return nil
	})
	if isUniqueViolation(err) {
		return SenderID{}, ErrConflict
	}
	if err != nil {
		return SenderID{}, fmt.Errorf("store: create sender id: %w", err)
	}
	return created, nil
}

// SetSenderVoiceCode stores the code the verification call will speak.
func SetSenderVoiceCode(ctx context.Context, pool *pgxpool.Pool, id Identity,
	senderID uuid.UUID, code string) error {

	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`UPDATE sender_ids SET voice_code = $1, voice_verified = false WHERE id = $2`,
			code, senderID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
	if errors.Is(err, ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("store: set voice code: %w", err)
	}
	return nil
}

// MarkSenderVoiceVerified clears the code as it verifies, so the same code
// cannot be replayed against a later verification attempt.
func MarkSenderVoiceVerified(ctx context.Context, pool *pgxpool.Pool, id Identity, senderID uuid.UUID) error {
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`UPDATE sender_ids SET voice_verified = true, voice_code = NULL WHERE id = $1`,
			senderID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
	if errors.Is(err, ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("store: mark voice verified: %w", err)
	}
	return nil
}

// Template is a message body tied to a sender, with its variables extracted.
type Template struct {
	ID              uuid.UUID
	SenderID        uuid.UUID
	Name            string
	Channel         string
	Country         string
	Body            *string
	Category        *string
	Variables       []string
	CtaURL          *string
	Status          string
	RejectionReason *string
	CreatedAt       time.Time

	// ExternalID is the DLT content-template id and DltCategory the category
	// DLT approved it under. Both come from the customer's own DLT
	// registration; nothing here derives or defaults either.
	//
	// DltCategory is deliberately separate from Category. Category is Meta's
	// WhatsApp taxonomy, DltCategory is India's, and both spell TRANSACTIONAL
	// while meaning different things — Meta's is ordinary, DLT's is restricted
	// to banking and OTP traffic. One column for both would mis-file Indian
	// traffic with nothing to catch it until DLT complained.
	ExternalID  *string
	DltCategory *string

	// Channel-specific message content, carried as raw JSON exactly as the
	// contract defines it. Kept as bytes rather than decoded into a Go type
	// here because each is a discriminated union whose variants are generated
	// from the contract — the API layer owns those types, and decoding twice
	// would mean two definitions of the same shape. Exactly one of the three is
	// non-nil for any template; the database enforces that against the channel.
	RCSContent   []byte
	WAContent    []byte
	EmailContent []byte
	// WADefinition is a WhatsApp template on Meta's component model, and
	// WAState Meta's standing for it, which decides whether it can be sent.
	WADefinition []byte
	WAState      []byte

	// The carrier's own approval, which is not the same approval as Status.
	// See db/migrations/00037_rcs_carrier_templates.sql — a template can be
	// approved here and unknown to Airtel, and every send of it then fails at
	// the gateway.
	CarrierVendor          *string
	CarrierTemplateID      *string
	CarrierStatus          string
	CarrierRejectionReason *string
	CarrierSubmittedAt     *time.Time
	CarrierUpdatedAt       *time.Time
}

const templateColumns = `id, sender_id, name, channel, country, body, category,
	external_id, dlt_category,
	variables, cta_url, status, rejection_reason, created_at,
	rcs_content, wa_content, email_content,
	carrier_vendor, carrier_template_id, carrier_status,
	carrier_rejection_reason, carrier_submitted_at, carrier_updated_at, wa_definition, wa_state`

func scanTemplate(row pgx.Row) (Template, error) {
	var t Template
	err := row.Scan(&t.ID, &t.SenderID, &t.Name, &t.Channel, &t.Country, &t.Body,
		&t.Category, &t.ExternalID, &t.DltCategory,
		&t.Variables, &t.CtaURL, &t.Status, &t.RejectionReason, &t.CreatedAt,
		&t.RCSContent, &t.WAContent, &t.EmailContent,
		&t.CarrierVendor, &t.CarrierTemplateID, &t.CarrierStatus,
		&t.CarrierRejectionReason, &t.CarrierSubmittedAt, &t.CarrierUpdatedAt,
		&t.WADefinition, &t.WAState)
	return t, err
}

// CatalogueFilter narrows a template or sender-id list before it is paged.
//
// Shared by both because they filter on the same four things. Filtering in the
// WHERE rather than over the returned page is the whole point: a search that
// only sees the current page is worse than none, because it looks like it works.
type CatalogueFilter struct {
	Channel *string
	Status  *string
	Country *string
	Search  *string
	Page    int
	Limit   int
}

func ListTemplates(ctx context.Context, pool *pgxpool.Pool, id Identity,
	filter CatalogueFilter) ([]Template, int, error) {

	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	offset := pageOffset(filter.Page, limit)
	const where = `
		WHERE ($1::text IS NULL OR channel = $1)
		  AND ($2::text IS NULL OR status  = $2)
		  AND ($3::text IS NULL OR country = $3)
		  AND ($4::text IS NULL OR name ILIKE '%' || $4 || '%')`

	var out []Template
	var total int
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM templates`+where,
			filter.Channel, filter.Status, filter.Country, filter.Search).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx,
			`SELECT `+templateColumns+` FROM templates`+where+`
			 ORDER BY created_at DESC, id DESC
			 LIMIT $5 OFFSET $6`,
			filter.Channel, filter.Status, filter.Country, filter.Search, limit, offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			template, err := scanTemplate(rows)
			if err != nil {
				return err
			}
			out = append(out, template)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, 0, fmt.Errorf("store: list templates: %w", err)
	}
	return out, total, nil
}

// ApprovedTemplatesForSender reads every approved template on one sender, with
// no page limit: a match against the 201st must be found as surely as against
// the first.
func ApprovedTemplatesForSender(ctx context.Context, pool *pgxpool.Pool, id Identity,
	senderID uuid.UUID) ([]Template, error) {

	var out []Template
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+templateColumns+` FROM templates
			WHERE sender_id = $1 AND status = 'approved'
			ORDER BY created_at DESC, id DESC`, senderID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			template, err := scanTemplate(rows)
			if err != nil {
				return err
			}
			out = append(out, template)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("store: approved templates for sender: %w", err)
	}
	return out, nil
}

func GetTemplate(ctx context.Context, pool *pgxpool.Pool, id Identity, templateID uuid.UUID) (Template, error) {
	var template Template
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		var err error
		template, err = scanTemplate(tx.QueryRow(ctx,
			`SELECT `+templateColumns+` FROM templates WHERE id = $1`, templateID))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Template{}, ErrNotFound
	}
	if err != nil {
		return Template{}, fmt.Errorf("store: get template: %w", err)
	}
	return template, nil
}

// nullableJSON keeps an absent payload as SQL NULL rather than the two bytes
// "{}" or an empty string. jsonb rejects the empty string outright, and "{}"
// would store "this template has WhatsApp content, and it is empty" — which the
// channel-matching CHECK then reads as a WhatsApp payload on whatever channel
// the template actually is.
func nullableJSON(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	return raw
}

func CreateTemplate(ctx context.Context, pool *pgxpool.Pool, id Identity, template Template) (Template, error) {
	var created Template
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		var err error
		created, err = scanTemplate(tx.QueryRow(ctx, `
			INSERT INTO templates (tenant_id, sender_id, name, channel, country,
			    body, category, external_id, dlt_category, variables, cta_url,
			    rcs_content, wa_content, email_content, wa_definition, wa_state)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
			RETURNING `+templateColumns,
			id.TenantID, template.SenderID, template.Name, template.Channel,
			template.Country, template.Body, template.Category,
			template.ExternalID, template.DltCategory,
			template.Variables, template.CtaURL,
			// Columns are named explicitly above. An insert bound to table
			// order broke every send once already, the day a column was added
			// to the message table — see internal/store/messages.go.
			nullableJSON(template.RCSContent),
			nullableJSON(template.WAContent),
			nullableJSON(template.EmailContent), nullableJSON(template.WADefinition),
			nullableJSON(template.WAState)))
		return err
	})
	if isUniqueViolation(err) {
		return Template{}, ErrConflict
	}
	if err != nil {
		return Template{}, fmt.Errorf("store: create template: %w", err)
	}
	return created, nil
}

// TemplateReferences reports everything using a template, per kind, so a
// refused delete can name what is in the way.
//
// Only Campaigns and CampaignFallback have a foreign key behind them. Journeys
// hold their steps as JSONB, and a Verify service holds no template id at all —
// it carries OTP copy, and an approved template on the same sender whose words
// match that copy is what makes the service live. Both of those the database
// would let you delete straight through, so both are counted here.
// VerifyServices is filled by the caller, which owns the copy-matching rule.
type TemplateReferences struct {
	Campaigns        int
	CampaignFallback int
	Journeys         int
	VerifyServices   int
}

// Total is what decides whether a delete may proceed.
func (r TemplateReferences) Total() int {
	return r.Campaigns + r.CampaignFallback + r.Journeys + r.VerifyServices
}

// CountTemplateReferences counts the three kinds a query can see. The caller
// adds VerifyServices.
func CountTemplateReferences(ctx context.Context, pool *pgxpool.Pool, id Identity,
	templateID uuid.UUID) (TemplateReferences, error) {

	var refs TemplateReferences
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT
			  (SELECT count(*) FROM campaigns WHERE template_id = $1),
			  (SELECT count(*) FROM campaigns WHERE fallback_template_id = $1),
			  -- steps is a JSONB array of objects; a send step names its
			  -- template and nothing stops the row from outliving it.
			  (SELECT count(*) FROM journeys
			     WHERE steps @> jsonb_build_array(jsonb_build_object('templateId', $1::text)))`,
			templateID).Scan(&refs.Campaigns, &refs.CampaignFallback, &refs.Journeys)
	})
	if err != nil {
		return TemplateReferences{}, fmt.Errorf("store: count template references: %w", err)
	}
	return refs, nil
}

// UpdateTemplate writes an edited template.
//
// The caller has read the row, decided what this status allows to change and
// built the record it wants; this writes those columns and nothing else. Which
// is why it takes a whole Template rather than a pointer per field: the rule
// about what may change lives with the status rule, in one place, not spread
// across eleven arguments here.
func UpdateTemplate(ctx context.Context, pool *pgxpool.Pool, id Identity,
	template Template) (Template, error) {

	var updated Template
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		var err error
		updated, err = scanTemplate(tx.QueryRow(ctx, `
			UPDATE templates SET
			    name             = $2,
			    body             = $3,
			    category         = $4,
			    external_id      = $5,
			    dlt_category     = $6,
			    variables        = $7,
			    cta_url          = $8,
			    rcs_content      = $9,
			    wa_content       = $10,
			    email_content    = $11,
			    status           = $12,
			    rejection_reason = $13
			WHERE id = $1
			RETURNING `+templateColumns,
			template.ID, template.Name, template.Body, template.Category,
			template.ExternalID, template.DltCategory, template.Variables,
			template.CtaURL,
			nullableJSON(template.RCSContent),
			nullableJSON(template.WAContent),
			nullableJSON(template.EmailContent),
			template.Status, template.RejectionReason))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Template{}, ErrNotFound
	}
	// The new name may already belong to another template on this tenant.
	if isUniqueViolation(err) {
		return Template{}, ErrConflict
	}
	if err != nil {
		return Template{}, fmt.Errorf("store: update template: %w", err)
	}
	return updated, nil
}

// DeleteTemplate removes a template nothing references.
//
// Callers must have checked CountTemplateReferences first; this is the last
// line rather than the only one, because two of the four references have no
// foreign key to stop them.
func DeleteTemplate(ctx context.Context, pool *pgxpool.Pool, id Identity,
	templateID uuid.UUID) error {

	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM templates WHERE id = $1`, templateID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
	if errors.Is(err, ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("store: delete template: %w", err)
	}
	return nil
}

// Registration is one regulatory filing.
type Registration struct {
	ID              uuid.UUID
	Country         string
	ObjectKey       string
	Status          string
	RejectionReason *string
	ExternalID      *string
	Fields          map[string]any
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

const registrationColumns = `id, country, object_key, status, rejection_reason,
	external_id, fields, created_at, updated_at`

func scanRegistration(row pgx.Row) (Registration, error) {
	var r Registration
	var raw []byte
	err := row.Scan(&r.ID, &r.Country, &r.ObjectKey, &r.Status, &r.RejectionReason,
		&r.ExternalID, &raw, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return Registration{}, err
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &r.Fields); err != nil {
			return Registration{}, fmt.Errorf("decode fields: %w", err)
		}
	}
	if r.Fields == nil {
		r.Fields = map[string]any{}
	}
	return r, nil
}

func ListRegistrations(ctx context.Context, pool *pgxpool.Pool, id Identity) ([]Registration, error) {
	var out []Registration
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx,
			`SELECT `+registrationColumns+` FROM registrations ORDER BY created_at DESC`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			registration, err := scanRegistration(rows)
			if err != nil {
				return err
			}
			out = append(out, registration)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("store: list registrations: %w", err)
	}
	return out, nil
}

func GetRegistration(ctx context.Context, pool *pgxpool.Pool, id Identity, registrationID uuid.UUID) (Registration, error) {
	var registration Registration
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		var err error
		registration, err = scanRegistration(tx.QueryRow(ctx,
			`SELECT `+registrationColumns+` FROM registrations WHERE id = $1`, registrationID))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Registration{}, ErrNotFound
	}
	if err != nil {
		return Registration{}, fmt.Errorf("store: get registration: %w", err)
	}
	return registration, nil
}

func CreateRegistration(ctx context.Context, pool *pgxpool.Pool, id Identity, registration Registration) (Registration, error) {
	encoded, err := json.Marshal(registration.Fields)
	if err != nil {
		return Registration{}, fmt.Errorf("store: encode fields: %w", err)
	}
	var created Registration
	err = WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		var err error
		// A REJECTED registration is resubmittable; anything else is a conflict.
		//
		// This was a plain INSERT, so the UNIQUE (tenant_id, country,
		// object_key) turned every resubmission into a 409 — including the
		// legitimate one. The console showed the rejection reason, showed the
		// remediation telling the customer exactly what to correct, offered a
		// "Resubmit registration" button, and then refused with "already
		// registered for India (DLT)". A rejection was a dead end: the only way
		// out was for an operator to edit the database.
		//
		// The regulator holds one record per tenant per object, so correcting
		// it is an UPDATE of that record — not a second application. The
		// rejection reason is cleared with it, otherwise the screen keeps
		// showing why the PREVIOUS attempt failed next to a submission that has
		// not been judged yet.
		//
		// WHERE status = 'rejected' is what keeps this from being a way to
		// silently overwrite an approved registration, or to reset one that is
		// mid-review: those still raise the unique violation below.
		created, err = scanRegistration(tx.QueryRow(ctx, `
			INSERT INTO registrations (tenant_id, country, object_key, fields, external_id)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (tenant_id, country, object_key) WHERE object_key <> 'cta_whitelist' DO UPDATE
			   SET fields           = EXCLUDED.fields,
			       -- A resubmission carries whatever id the NEW submission
			       -- supplied, including none. Never the previously approved
			       -- value carried forward silently.
			       external_id      = EXCLUDED.external_id,
			       status           = 'pending_review',
			       rejection_reason = NULL,
			       updated_at       = now()
			   WHERE registrations.status = 'rejected'
			RETURNING `+registrationColumns,
			id.TenantID, registration.Country, registration.ObjectKey, encoded,
			registration.ExternalID))
		// A DO UPDATE whose WHERE excludes the row returns NO rows rather than
		// raising — so without this, resubmitting over a pending or approved
		// registration would surface as a scan error instead of the conflict it
		// actually is.
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
		return err
	})
	if errors.Is(err, ErrConflict) {
		return Registration{}, ErrConflict
	}
	if isUniqueViolation(err) {
		return Registration{}, ErrConflict
	}
	if err != nil {
		return Registration{}, fmt.Errorf("store: create registration: %w", err)
	}
	return created, nil
}

// RegistrationStatus reports one object's approval state, for the dependsOn
// check. Absent means never filed, which is distinct from filed-and-pending.
func RegistrationStatus(ctx context.Context, pool *pgxpool.Pool, id Identity,
	country, objectKey string) (string, error) {

	var status string
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT status FROM registrations WHERE country = $1 AND object_key = $2
			 ORDER BY (status = 'approved') DESC LIMIT 1`,
			country, objectKey).Scan(&status)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("store: registration status: %w", err)
	}
	return status, nil
}

// ClearSenderVoiceCode discards a pending verification code.
//
// Called when someone enters the wrong one. The code is six digits, and leaving
// it valid after a failed attempt makes it brute-forceable by anyone holding a
// session: a million guesses is minutes of scripted requests, and the prize is
// the right to place calls under a number you do not own. Burning it on the
// first miss costs an honest user one extra call and costs an attacker the
// whole attack.
func ClearSenderVoiceCode(ctx context.Context, pool *pgxpool.Pool, id Identity,
	senderID uuid.UUID) error {

	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`UPDATE sender_ids SET voice_code = NULL WHERE id = $1`, senderID)
		return err
	})
	if err != nil {
		return fmt.Errorf("store: clear voice code: %w", err)
	}
	return nil
}

// SaveCarrierTemplateRegistration records what a carrier said about one of our
// templates — either the id it issued when we submitted it, or a code the
// customer obtained in the carrier's own portal.
//
// Scoped to the tenant like every other template write. The webhook path, which
// arrives with no tenant at all, uses ApplyCarrierTemplateStatus instead.
func SaveCarrierTemplateRegistration(ctx context.Context, pool *pgxpool.Pool, id Identity,
	templateID uuid.UUID, vendor, carrierTemplateID, status, rejectionReason string,
	submitted bool) (Template, error) {

	var updated Template
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		var err error
		updated, err = scanTemplate(tx.QueryRow(ctx, `
			UPDATE templates
			   SET carrier_vendor           = $2,
			       carrier_template_id      = $3,
			       carrier_status           = $4,
			       carrier_rejection_reason = NULLIF($5, ''),
			       -- A fresh submission restarts the clock. Kept on attach, where
			       -- nothing was sent to the carrier by us.
			       carrier_submitted_at     = CASE WHEN $6 THEN now()
			                                       ELSE COALESCE(carrier_submitted_at, now()) END,
			       carrier_updated_at       = now()
			 WHERE id = $1
			RETURNING `+templateColumns,
			templateID, vendor, carrierTemplateID, status, rejectionReason, submitted))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Template{}, ErrNotFound
	}
	// Two tenants cannot hold the same carrier template id: the unique index
	// exists so a status webhook, which matches on that id alone, can never
	// deliver one tenant's approval to another.
	if isUniqueViolation(err) {
		return Template{}, ErrConflict
	}
	if err != nil {
		return Template{}, fmt.Errorf("store: save carrier template registration: %w", err)
	}
	return updated, nil
}

// PendingCarrierTemplate is one template waiting on a carrier's review, with
// what the carrier's status call needs to ask about it.
type PendingCarrierTemplate struct {
	Vendor            string // templates.carrier_vendor: airtel, vi, ...
	CarrierTemplateID string
	// CarrierAgentID is the carrier's own id for the agent the template was
	// registered under: the agent of the template's sender, launched on that
	// carrier. Empty when the sender has no such launch.
	CarrierAgentID string
}

// ListPendingCarrierTemplates reads the templates a carrier has not decided
// on yet, across every tenant, oldest submission first, at most limit.
//
// On the OPERATOR pool, like ApplyCarrierTemplateStatus: the poller that reads
// these acts for the carrier, not for a tenant.
func ListPendingCarrierTemplates(ctx context.Context, operatorPool *pgxpool.Pool,
	limit int) ([]PendingCarrierTemplate, error) {

	rows, err := operatorPool.Query(ctx, `
		SELECT t.carrier_vendor, t.carrier_template_id, COALESCE(l.carrier_agent_id, '')
		  FROM templates t
		  JOIN sender_ids s ON s.id = t.sender_id
		  LEFT JOIN rcs_agent_carrier_launches l
		         ON l.agent_id = s.rcs_agent_id
		        AND l.carrier = upper(t.carrier_vendor)
		 WHERE t.carrier_status = 'pending'
		   AND t.carrier_vendor IS NOT NULL
		   AND t.carrier_template_id IS NOT NULL
		 ORDER BY t.carrier_submitted_at NULLS LAST, t.id
		 LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("store: list pending carrier templates: %w", err)
	}
	defer rows.Close()
	var pending []PendingCarrierTemplate
	for rows.Next() {
		var p PendingCarrierTemplate
		if err := rows.Scan(&p.Vendor, &p.CarrierTemplateID, &p.CarrierAgentID); err != nil {
			return nil, fmt.Errorf("store: list pending carrier templates: %w", err)
		}
		pending = append(pending, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list pending carrier templates: %w", err)
	}
	return pending, nil
}

// ApplyCarrierTemplateStatus records an approval or rejection that arrived on a
// carrier webhook.
//
// It runs on the OPERATOR pool, not a tenant one, because the payload carries
// the carrier's template id and nothing else — there is no tenant to scope to
// until the row itself is found. That is exactly why the (vendor, id) pair is
// unique: without it this would be a cross-tenant write with a guessable key.
//
// Returns ErrNotFound for an id we do not hold. Callers must treat that as an
// ordinary outcome and still answer the carrier 200: a webhook for a template
// registered by some other system is not our error to retry forever.
func ApplyCarrierTemplateStatus(ctx context.Context, operatorPool *pgxpool.Pool,
	vendor, carrierTemplateID, status, rejectionReason string) (uuid.UUID, error) {

	var templateID uuid.UUID
	err := operatorPool.QueryRow(ctx, `
		UPDATE templates
		   SET carrier_status           = $3,
		       carrier_rejection_reason = NULLIF($4, ''),
		       carrier_updated_at       = now()
		 WHERE carrier_vendor = $1 AND carrier_template_id = $2
		RETURNING id`,
		vendor, carrierTemplateID, status, rejectionReason).Scan(&templateID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("store: apply carrier template status: %w", err)
	}
	return templateID, nil
}

// SenderReferences counts what still points at a sender, by kind.
//
// Only two of the five kinds are foreign keys. A journey's steps and a Verify
// service's channels carry senderId inside JSONB, so the database would let a
// delete through and strand them silently — the campaign would stop and nothing
// would say why. Counting them here is what makes the refusal honest.
type SenderReferences struct {
	Templates        int
	Campaigns        int
	CampaignFallback int
	Journeys         int
	VerifyServices   int
}

// Total is what decides whether a delete may proceed.
func (r SenderReferences) Total() int {
	return r.Templates + r.Campaigns + r.CampaignFallback + r.Journeys + r.VerifyServices
}

// CountSenderReferences reports everything using a sender, per kind, so the
// refusal can name what is in the way rather than saying "in use" and leaving
// the caller with nothing to act on.
func CountSenderReferences(ctx context.Context, pool *pgxpool.Pool, id Identity,
	senderID uuid.UUID) (SenderReferences, error) {

	var refs SenderReferences
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT
			  (SELECT count(*) FROM templates WHERE sender_id = $1),
			  (SELECT count(*) FROM campaigns WHERE sender_id = $1),
			  (SELECT count(*) FROM campaigns WHERE fallback_sender_id = $1),
			  -- steps and channels are JSONB arrays of objects; a sender is in
			  -- use if any element names it.
			  (SELECT count(*) FROM journeys
			     WHERE steps @> jsonb_build_array(jsonb_build_object('senderId', $1::text))),
			  (SELECT count(*) FROM verify_services
			     WHERE channels @> jsonb_build_array(jsonb_build_object('senderId', $1::text)))`,
			senderID).Scan(&refs.Templates, &refs.Campaigns, &refs.CampaignFallback,
			&refs.Journeys, &refs.VerifyServices)
	})
	if err != nil {
		return SenderReferences{}, fmt.Errorf("store: count sender references: %w", err)
	}
	return refs, nil
}

// DeleteSenderID removes a sender and the DNS records that hang off it.
//
// Callers must have checked CountSenderReferences first; this is the last line
// rather than the only one, because the JSONB references have no foreign key to
// stop them.
func DeleteSenderID(ctx context.Context, pool *pgxpool.Pool, id Identity,
	senderID uuid.UUID) error {

	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM sender_ids WHERE id = $1`, senderID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
	if errors.Is(err, ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("store: delete sender id: %w", err)
	}
	return nil
}

// UpdateSenderID applies a correction. Only non-nil fields change; clearing the
// registry id is expressed by clearRegistrationID rather than by a nil pointer,
// because nil already means "leave it alone".
func UpdateSenderID(ctx context.Context, pool *pgxpool.Pool, id Identity, senderID uuid.UUID,
	header, displayName, registrationID *string, clearRegistrationID bool) (SenderID, error) {

	var updated SenderID
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		var err error
		updated, err = scanSender(tx.QueryRow(ctx, `
			UPDATE sender_ids SET
			    header       = COALESCE($2, header),
			    display_name = COALESCE($3, display_name),
			    external_id  = CASE WHEN $5 THEN NULL ELSE COALESCE($4, external_id) END
			WHERE id = $1
			RETURNING `+senderColumns,
			senderID, header, displayName, registrationID, clearRegistrationID))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return SenderID{}, ErrNotFound
	}
	// The corrected header may already belong to another sender on the same
	// channel and country — the same collision the create path reports.
	if isUniqueViolation(err) {
		return SenderID{}, ErrConflict
	}
	if err != nil {
		return SenderID{}, fmt.Errorf("store: update sender id: %w", err)
	}
	return updated, nil
}

// DLTEntityID is the tenant's DLT principal-entity id for a country: the id the
// operator issued when it approved the tenant's pe_rtm_entity registration.
// Every SMS to an Indian handset carries it, and an operator's DLT scrubber
// rejects one without it. Empty with ErrNotFound when the tenant has none.
func DLTEntityID(ctx context.Context, pool *pgxpool.Pool, id Identity, country string) (string, error) {
	var entityID string
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT external_id FROM registrations
			 WHERE country = $1 AND object_key = 'pe_rtm_entity'
			   AND status = 'approved' AND external_id IS NOT NULL
			 ORDER BY updated_at DESC LIMIT 1`, country).Scan(&entityID)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("store: dlt entity id: %w", err)
	}
	return entityID, nil
}

// CachedDLTEntityID is DLTEntityID behind the send path's cache: it is read for
// every SMS and changes only when an operator approves a registration. A miss is
// cached too, so a tenant with no entity does not pay a query per message.
func CachedDLTEntityID(ctx context.Context, pool *pgxpool.Pool, cache *HotCache,
	id Identity, country string) string {

	key := "dltentity:" + id.TenantID.String() + ":" + country
	if value, found := cache.Get(key); found {
		return value.(string)
	}
	entityID, err := DLTEntityID(ctx, pool, id, country)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return "" // not cached: a transient failure should not stick
	}
	cache.Put(key, entityID)
	return entityID
}

// EntityRegistered reports whether every entity-tier registration the country's
// regime declares is approved for this tenant: India's principal entity and
// telemarketer mapping, the US brand and campaign. A country with no regime, or
// a stub regime with nothing to register, has nothing outstanding.
func EntityRegistered(ctx context.Context, pool *pgxpool.Pool, id Identity, country string) (bool, error) {
	regime, known := compliance.For(country)
	if !known {
		return true, nil
	}
	var keys []string
	for _, object := range regime.RegistrationObjects() {
		if object.Tier == compliance.TierEntity {
			keys = append(keys, object.Key)
		}
	}
	if len(keys) == 0 {
		return true, nil
	}
	var approved int
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT count(DISTINCT object_key) FROM registrations
			 WHERE country = $1 AND object_key = ANY($2) AND status = 'approved'`,
			regime.Country(), keys).Scan(&approved)
	})
	if err != nil {
		return false, fmt.Errorf("store: entity registered: %w", err)
	}
	return approved == len(keys), nil
}

// CachedEntityRegistered is EntityRegistered behind the send path's cache. A
// lookup that fails counts as not registered, like every unreadable compliance
// answer, and is not cached so the next message asks again.
func CachedEntityRegistered(ctx context.Context, pool *pgxpool.Pool, cache *HotCache,
	id Identity, country string) bool {

	key := "entityregistered:" + id.TenantID.String() + ":" + country
	if value, found := cache.Get(key); found {
		return value.(bool)
	}
	registered, err := EntityRegistered(ctx, pool, id, country)
	if err != nil {
		return false
	}
	cache.Put(key, registered)
	return registered
}

// ApprovedLinkHosts are the website hosts on a tenant's approved-links list
// for a country: approved entries of kind url only.
func ApprovedLinkHosts(ctx context.Context, pool *pgxpool.Pool, cache *HotCache, id Identity,
	country string) ([]string, error) {

	key := ApprovedLinksKey(id.TenantID, country)
	if value, found := cache.Get(key); found {
		return value.([]string), nil
	}
	hosts := []string{}
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT fields ->> 'value' FROM registrations
			WHERE country = $1 AND object_key = 'cta_whitelist' AND status = 'approved'
			  AND fields ->> 'type' = 'url'`, country)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var host string
			if err := rows.Scan(&host); err != nil {
				return err
			}
			hosts = append(hosts, host)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("store: approved links: %w", err)
	}
	cache.Put(key, hosts)
	return hosts, nil
}

// ApprovedLinksKey is exported so a registration decision can drop the entry.
func ApprovedLinksKey(tenantID uuid.UUID, country string) string {
	return "approved-links:" + tenantID.String() + ":" + country
}
