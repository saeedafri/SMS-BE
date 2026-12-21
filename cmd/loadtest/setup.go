package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/pquerna/otp/totp"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saeedafri/sms-be/internal/domain/compliance"
	"github.com/saeedafri/sms-be/internal/store"
)

const (
	carrier          = "LOADTEST"
	operatorEmail    = "loadtest-ops@relay.test"
	operatorPassword = "loadtest-operator-pw-1"
	perSegmentMinor  = 12 // pricing_rates IN/SMS
)

type client struct {
	base  string
	token string
	http  *http.Client
}

func (c client) call(method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.base+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("content-type", "application/json")
	if c.token != "" {
		req.Header.Set("authorization", "Bearer "+c.token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return fmt.Errorf("%s %s = %d: %s", method, path, res.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil && len(raw) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}

type tenant struct {
	ID, Email, Sender, Template, List string
	// Agent is the carrier's id for the tenant's RCS agent.
	Agent  string
	api    client
	funded int64
}

// provision builds a sending tenant through the API, with SQL only for what an
// operator or the regulator approves and for the wallet top-up.
func provision(ctx context.Context, api client, admin *pgxpool.Pool, n int, channel string) (tenant, error) {
	t := tenant{Email: fmt.Sprintf("loadtest-%d@relay.test", time.Now().UnixNano())}
	var session struct {
		Token string `json:"token"`
	}
	if err := api.call("POST", "/v1/auth/signup", map[string]any{"fullName": "Load Test",
		"email": t.Email, "password": "loadtest-password-123", "orgName": "Load Test " + t.Email[9:19],
		"country": "IN"}, &session); err != nil {
		return t, err
	}
	t.api = api
	t.api.token = session.Token
	var me struct {
		TenantID string `json:"tenantId"`
	}
	if err := t.api.call("GET", "/v1/me", nil, &me); err != nil {
		return t, err
	}
	t.ID = me.TenantID

	regime, _ := compliance.For("IN")
	for _, object := range regime.RegistrationObjects() {
		if object.Tier != compliance.TierEntity {
			continue
		}
		if _, err := admin.Exec(ctx, `
			INSERT INTO registrations (tenant_id, country, object_key, status, external_id)
			VALUES ($1, 'IN', $2, 'approved', '1101000000000000001')
			ON CONFLICT (tenant_id, country, object_key) WHERE object_key <> 'cta_whitelist'
			DO UPDATE SET status = 'approved', external_id = EXCLUDED.external_id`,
			t.ID, object.Key); err != nil {
			return t, err
		}
	}

	if channel == "RCS" {
		if err := provisionRCSSender(ctx, &t, admin); err != nil {
			return t, err
		}
	} else if err := provisionSMSSender(ctx, &t, admin); err != nil {
		return t, err
	}

	// Twice the whole campaign: launch refuses a campaign its estimate's high end
	// does not cover.
	t.funded = int64(n)*pricePerMessage(channel)*2 + 100_000
	identity := store.Identity{TenantID: uuid.MustParse(t.ID)}
	if _, err := store.AppendLedgerEntry(ctx, admin, identity, store.LedgerEntry{
		Currency: "INR", Type: "topup", AmountMinor: t.funded, Description: "Load test funding",
	}); err != nil {
		return t, err
	}

	var list struct {
		ID string `json:"id"`
	}
	if err := t.api.call("POST", "/v1/contact-lists", map[string]any{"name": "Load test"}, &list); err != nil {
		return t, err
	}
	t.List = list.ID
	return t, nil
}

// provisionSMSSender registers an SMS sender and a DLT template and approves
// both, as the regulator and an operator would.
func provisionSMSSender(ctx context.Context, t *tenant, admin *pgxpool.Pool) error {
	var sender struct {
		ID string `json:"id"`
	}
	if err := t.api.call("POST", "/v1/sender-ids", map[string]any{
		"header": "LOADTS", "channel": "SMS", "country": "IN"}, &sender); err != nil {
		return err
	}
	t.Sender = sender.ID
	if _, err := admin.Exec(ctx, `UPDATE sender_ids SET status = 'approved' WHERE id = $1`, t.Sender); err != nil {
		return err
	}
	var template struct {
		ID string `json:"id"`
	}
	if err := t.api.call("POST", "/v1/templates", map[string]any{
		"name": "Load test order update", "senderId": t.Sender, "channel": "SMS", "country": "IN",
		"body": "Hi {{firstName}}, your order has shipped and arrives tomorrow.", "dltCategory": "SERVICE_IMPLICIT",
	}, &template); err != nil {
		return err
	}
	t.Template = template.ID
	if _, err := admin.Exec(ctx, `UPDATE templates SET status = 'approved',
		external_id = '1107000000000000001' WHERE id = $1`, t.Template); err != nil {
		return err
	}

	return nil
}

// pricePerMessage is pricing_rates for IN on the channel, one segment.
func pricePerMessage(channel string) int64 {
	if channel == "RCS" {
		return perRCSMessageMinor
	}
	return perSegmentMinor
}

// loadContacts copies n opted-in Indian numbers into the tenant's list.
func loadContacts(ctx context.Context, admin *pgxpool.Pool, t tenant, n int) error {
	tenantID, listID := uuid.MustParse(t.ID), uuid.MustParse(t.List)
	ids := make([]uuid.UUID, n)
	fields := []byte(`{"firstName":"Asha"}`)
	consent := []byte(`{"SMS":"opted_in","RCS":"opted_in"}`)
	now := time.Now().UTC().Format(time.RFC3339)
	consentedAt := []byte(fmt.Sprintf(`{"SMS":%q,"RCS":%q}`, now, now))
	i := 0
	if _, err := admin.CopyFrom(ctx, pgx.Identifier{"contacts"},
		[]string{"id", "tenant_id", "msisdn", "country", "fields", "consent", "consented_at"},
		pgx.CopyFromFunc(func() ([]any, error) {
			if i == n {
				return nil, nil
			}
			ids[i] = uuid.New()
			row := []any{ids[i], tenantID, fmt.Sprintf("+9198%08d", i), "IN", fields, consent, consentedAt}
			i++
			return row, nil
		})); err != nil {
		return fmt.Errorf("copy contacts: %w", err)
	}
	j := 0
	_, err := admin.CopyFrom(ctx, pgx.Identifier{"contact_list_members"},
		[]string{"list_id", "contact_id", "tenant_id"},
		pgx.CopyFromFunc(func() ([]any, error) {
			if j == n {
				return nil, nil
			}
			j++
			return []any{listID, ids[j-1], tenantID}, nil
		}))
	if err != nil {
		return fmt.Errorf("copy list members: %w", err)
	}
	_, err = admin.Exec(ctx, `ANALYZE contacts; ANALYZE contact_list_members`)
	return err
}

// operatorLogin signs the load-test operator in, creating it with
// operator-admin the first time. operator-admin reads the password from a
// terminal only, so it runs under script(1) for a pty.
func operatorLogin(api client) (client, error) {
	token, err := operatorSession(api)
	if err != nil {
		cmd := exec.Command("script", "-q", "/dev/null", "docker", "exec", "-it", apiContainer,
			"/opt/relay/operator-admin", "create", operatorEmail, "Load Test", "--role", "admin")
		stdin, _ := cmd.StdinPipe()
		go func() {
			for range 2 {
				time.Sleep(2 * time.Second)
				fmt.Fprintln(stdin, operatorPassword)
			}
			time.Sleep(2 * time.Second)
			stdin.Close()
		}()
		if out, createErr := cmd.CombinedOutput(); createErr != nil {
			return client{}, fmt.Errorf("operator-admin create: %v: %s", createErr, out)
		}
		if token, err = operatorSession(api); err != nil {
			return client{}, err
		}
	}
	operator := api
	operator.token = token
	if err := ensureOperatorMFA(operator); err != nil {
		return client{}, err
	}
	return operator, nil
}

// operatorTOTPFile keeps the load-test operator's authenticator secret between
// runs. Operator MFA is required (an operator without it can only enrol), so
// the tool enrols once, like a person with an authenticator app, and signs in
// with a code from then on. deploy/local is gitignored.
const operatorTOTPFile = "deploy/local/loadtest-operator.totp"

// operatorSession signs in, answering the MFA challenge when the operator has
// enrolled.
func operatorSession(api client) (string, error) {
	var out struct {
		Kind    string `json:"kind"`
		Session struct {
			Token string `json:"token"`
		} `json:"session"`
		Challenge struct {
			ChallengeToken string `json:"challengeToken"`
		} `json:"challenge"`
	}
	if err := api.call("POST", "/v1/operator/login",
		map[string]any{"email": operatorEmail, "password": operatorPassword}, &out); err != nil {
		return "", err
	}
	if out.Kind != "mfa_challenge" {
		return out.Session.Token, nil
	}
	secret, err := os.ReadFile(operatorTOTPFile)
	if err != nil {
		return "", fmt.Errorf("operator %s has MFA on but %s is missing: reset its MFA with operator-admin: %w",
			operatorEmail, operatorTOTPFile, err)
	}
	code, err := totp.GenerateCode(strings.TrimSpace(string(secret)), time.Now())
	if err != nil {
		return "", err
	}
	// /login/mfa answers with the session itself ({token, expiresAt}), not
	// the {kind, session} union /login uses.
	var session struct {
		Token string `json:"token"`
	}
	if err := api.call("POST", "/v1/operator/login/mfa", map[string]any{
		"challengeToken": out.Challenge.ChallengeToken, "code": code, "method": "totp"}, &session); err != nil {
		return "", err
	}
	return session.Token, nil
}

// ensureOperatorMFA enrols the operator's second factor if it has none; every
// operator call but enrolment is refused until it does.
func ensureOperatorMFA(operator client) error {
	var me struct {
		MfaEnabled bool `json:"mfaEnabled"`
	}
	if err := operator.call("GET", "/v1/operator/me", nil, &me); err != nil {
		return err
	}
	if me.MfaEnabled {
		return nil
	}
	var enrol struct {
		Secret string `json:"secret"`
	}
	if err := operator.call("POST", "/v1/operator/mfa/enroll", nil, &enrol); err != nil {
		return fmt.Errorf("enrol operator mfa: %w", err)
	}
	if err := os.WriteFile(operatorTOTPFile, []byte(enrol.Secret+"\n"), 0o600); err != nil {
		return err
	}
	code, err := totp.GenerateCode(enrol.Secret, time.Now())
	if err != nil {
		return err
	}
	if err := operator.call("POST", "/v1/operator/mfa/confirm", map[string]any{"code": code}, nil); err != nil {
		return fmt.Errorf("confirm operator mfa: %w", err)
	}
	return nil
}

type bindPlan struct {
	host, prefix             string
	port, binds, tps, window int
}

// openRoute retires any earlier run's LOADTEST connections and routes, then
// creates the binds and the IN SMS route over them.
func openRoute(operator client, plan bindPlan) (route string, connections []string, err error) {
	if err := closeRoute(operator, "", nil); err != nil {
		return "", nil, err
	}
	for i := range plan.binds {
		var created struct {
			ID string `json:"id"`
		}
		if err := operator.call("POST", "/v1/operator/connections", map[string]any{
			"label": fmt.Sprintf("Load test bind %d", i+1), "carrier": carrier, "environment": "test",
			"host": plan.host, "port": plan.port, "systemId": fmt.Sprintf("%s%d", plan.prefix, i),
			"bindType": "transceiver", "password": "loadtest", "maxTps": plan.tps, "windowSize": plan.window,
		}, &created); err != nil {
			return "", connections, err
		}
		connections = append(connections, created.ID)
		if err := operator.call("POST", "/v1/operator/connections/"+created.ID+"/enable", nil, nil); err != nil {
			return "", connections, err
		}
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := operator.call("POST", "/v1/operator/routes", map[string]any{
		"country": "IN", "channel": "SMS", "carrier": carrier, "label": "Load test route",
		"complianceStanding": "registered", "costPerSegmentMinor": 9, "currency": "INR",
		"connectionId": connections[0],
	}, &created); err != nil {
		return "", connections, err
	}
	if err := operator.call("POST", "/v1/operator/routes/"+created.ID+"/enable", nil, nil); err != nil {
		return created.ID, connections, err
	}
	return created.ID, connections, nil
}

// closeRoute disables and deletes the route and connections; with none named
// it finds every LOADTEST one.
func closeRoute(operator client, route string, connections []string) error {
	routes := []string{route}
	if route == "" && connections == nil {
		var page struct {
			Routes []struct {
				ID      string `json:"id"`
				Carrier string `json:"carrier"`
			} `json:"routes"`
		}
		if err := operator.call("GET", "/v1/operator/routes", nil, &page); err != nil {
			return err
		}
		routes = nil
		for _, r := range page.Routes {
			if r.Carrier == carrier {
				routes = append(routes, r.ID)
			}
		}
		var list struct {
			Connections []struct {
				ID      string `json:"id"`
				Carrier string `json:"carrier"`
			} `json:"connections"`
		}
		if err := operator.call("GET", "/v1/operator/connections?carrier="+url.QueryEscape(carrier), nil, &list); err != nil {
			return err
		}
		for _, c := range list.Connections {
			if c.Carrier == carrier {
				connections = append(connections, c.ID)
			}
		}
	}
	for _, id := range routes {
		if id == "" {
			continue
		}
		_ = operator.call("POST", "/v1/operator/routes/"+id+"/disable", nil, nil)
		if err := operator.call("DELETE", "/v1/operator/routes/"+id, nil, nil); err != nil {
			return err
		}
	}
	for _, id := range connections {
		_ = operator.call("POST", "/v1/operator/connections/"+id+"/disable", nil, nil)
		if err := operator.call("DELETE", "/v1/operator/connections/"+id, nil, nil); err != nil {
			return err
		}
	}
	return nil
}

// dropTenant deletes the tenant's Postgres rows and its ClickHouse messages.
// The wallet ledger is append-only, so its trigger is switched off for the
// delete inside one transaction, as the test harness does.
func dropTenant(ctx context.Context, admin *pgxpool.Pool, t tenant) error {
	tx, err := admin.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, statement := range []string{
		`ALTER TABLE wallet_ledger DISABLE TRIGGER wallet_ledger_append_only`,
		`DELETE FROM tenants WHERE id = '` + t.ID + `'`,
		`ALTER TABLE wallet_ledger ENABLE TRIGGER wallet_ledger_append_only`,
		`DELETE FROM users WHERE email = '` + t.Email + `'`,
	} {
		if _, err := tx.Exec(ctx, statement); err != nil {
			return fmt.Errorf("%s: %w", statement, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if _, err := admin.Exec(ctx, `VACUUM FULL contacts, contact_list_members`); err != nil {
		return err
	}
	return nil
}

// truncateClickHouse empties the message tables. The local stack holds nothing
// but load-test traffic, and one TRUNCATE is far cheaper than a delete mutation
// per tenant over millions of rows.
func truncateClickHouse(ch clickhouse) error {
	for _, table := range []string{"messages", "message_events", "message_rollup_hourly",
		"campaign_counts", "message_refs"} {
		if _, err := ch.query("TRUNCATE TABLE IF EXISTS " + table); err != nil {
			return err
		}
	}
	return nil
}
