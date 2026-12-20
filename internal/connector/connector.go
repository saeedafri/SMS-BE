// Package connector is the seam between us and a carrier. Adding an
// aggregator or an SMPP bind means one new implementation of Connector — no
// change to the gate, the state machine, or the ledger.
package connector

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Submission is one message handed to a carrier.
type Submission struct {
	// Email is an EMAIL message's recipient, Content its filled document
	// ({subject, bodyHtml, bodyText}), From and FromName its sender, Headers
	// the ones the message must carry (List-Unsubscribe on marketing mail),
	// and UnsubscribeURL the footer link a marketing message ends with.
	Email          string
	Content        []byte
	From, FromName string
	Headers        map[string]string
	UnsubscribeURL string

	MessageID string
	// TenantID and CreatedAt are echoed back on a LateSubmit, so its message
	// can be read by primary key instead of searched for across every tenant.
	TenantID  string
	CreatedAt time.Time
	Msisdn    string
	Sender    string
	Body      string
	Channel   string
	Country   string

	// CarrierTemplateID is the id the CARRIER issued when it approved this
	// template — not Relay's own template id. RCS has no free-form send outside
	// an open conversation: both Indian gateways refuse one, so an RCS
	// submission without this is refused here rather than at the gateway.
	//
	// Empty for every other channel, where Body is the message.
	CarrierTemplateID string

	// TemplateVariables fill the template's slots.
	//
	// Ordered AND named, because the two carriers disagree about which they
	// need: Airtel's placeholders are positional ({{1}}, {{2}}) and it refuses
	// the send if fewer values arrive than the template declares; Vi's are named
	// ([DISCOUNT]) and travel as a JSON object. Relay's own templates are named.
	// Keeping both in one ordered list of pairs is what stops the two views
	// from drifting apart on the same message.
	//
	// Airtel caps each value at 30 characters.
	TemplateVariables []TemplateVariable

	// AgentID is the RBM agent this message goes out under — Airtel's agentId,
	// Vi's botId. It is the brand the handset draws: name, logo and colour.
	//
	// Per submission rather than per connector because a single batch can hold
	// several senders, and two senders in one tenant may hold different agents.
	// A connector-level field would make the brand a property of the DEPLOYMENT,
	// which is the arrangement this replaces.
	//
	// Empty on every channel but RCS, and a refusal on RCS — see ErrRCSNoAgent.
	AgentID string

	// Carrier is the operator the routes table chose for this message, in its
	// upper-case vocabulary. SMS goes over that operator's own bind; a channel
	// with a dedicated gateway ignores it.
	Carrier string

	// DLTEntityID and DLTTemplateID are India's DLT identity for an SMS: the
	// customer's principal-entity id and the registered content-template id.
	// Operators scrub every message against them and reject one that lacks
	// either. Empty outside India.
	DLTEntityID   string
	DLTTemplateID string

	// Priority marks traffic that must not wait behind bulk sends: OTPs. A
	// connector that shares capacity between messages serves these first.
	Priority bool

	// Promotional is a template DLT registered as promotional, checked against
	// the promotional window again where the message leaves.
	Promotional bool

	// TTLSeconds stops delivery attempts after a while and revokes the message.
	// Zero means the template's own TTL applies, or none. A send-time value
	// overrides the template's on both carriers.
	TTLSeconds int
}

// TemplateVariable is one filled slot.
type TemplateVariable struct {
	Name  string
	Value string
}

// Receipt is what a carrier says at submit time. Accepted here means the
// carrier took the message — NOT that a handset received it. Delivery arrives
// later and asynchronously, which is why this type deliberately has no
// "delivered" field to be misread.
type Receipt struct {
	MessageID  string
	Accepted   bool
	CarrierRef string
	ErrorCode  string

	// RetryAfter is how long the carrier asked us to wait before trying again,
	// from a throttled answer's Retry-After header. Zero when it named none.
	// Only meaningful with ErrorCode RCSThrottled; never stored.
	RetryAfter time.Duration
}

// RCSThrottled is the receipt code for a carrier saying "too fast": HTTP 429
// on every RCS gateway, Jio's errCodes 9 and 28 ("Account Level TPS limit
// Exceeded", JBM guide v2.3 PDF pp.32-33). It is not a refusal of the message:
// the RCS router sends it again after a pause (rcs_account.go), and only a
// message still throttled when its retry window closes is refused with it.
const RCSThrottled = "carrier_throttled"

var ErrConnectorUnavailable = errors.New("connector: unavailable")

type Health struct {
	Healthy bool
	Detail  string
}

// Connector submits batches. Batching is in the interface rather than left to
// callers because every real carrier protocol wants it — SMPP multiplexes over
// one bind, and HTTP aggregators charge per request.
type Connector interface {
	Name() string
	Submit(ctx context.Context, submissions []Submission) ([]Receipt, error)
	Health(ctx context.Context) Health
}

// DeliveryReport is a carrier telling us what happened to a message. It
// arrives minutes to hours after submission, over a completely separate
// channel from the submit call.
type DeliveryReport struct {
	// Carrier is the operator whose bind the receipt arrived on. Operators
	// number their messages independently, so a CarrierRef means nothing
	// without it: Airtel and Jio can both issue 4471902.
	Carrier    string
	CarrierRef string
	MessageID  string
	Delivered  bool
	// Read is set by an RCS read receipt, which the handset itself sends. It
	// implies Delivered: a message cannot be read without arriving.
	Read bool
	// ProviderBilling is the provider's own pricing for the message, as JSON,
	// copied as it came (Meta's pricing object). Information only.
	ProviderBilling string
	ErrorCode       string
	OccurredAt      time.Time

	// The carrier's own receipt, kept as it arrived so an operator can answer
	// "what did the network report". Stat is the status word verbatim (DELIVRD,
	// UNDELIV, ... for SMS; DELIVERED, READ, FAILED for RCS); empty means the
	// report carried none and no receipt is recorded.
	Stat string
	// ReceiptErr is the receipt's own err field. Not ErrorCode, which is ours.
	ReceiptErr string
	// SubmittedAt and DoneAt are the receipt's submit date and done date; zero
	// when it named none.
	SubmittedAt time.Time
	DoneAt      time.Time
	// Raw is the deliver_sm short_message exactly as received, empty for a
	// webhook channel. Never re-formatted: it is pasted into carrier tickets.
	Raw string
}

// InboundSMS is a handset's message to one of our addresses: a deliver_sm that
// is not a delivery receipt. To is the header or number it was sent to, which is
// the only thing that names the tenant.
type InboundSMS struct {
	Carrier string
	From    string
	To      string
	Text    string
}

// LateSubmit is an operator's answer to a submit the send path stopped waiting
// for: a submit_sm_resp that arrived after the timeout, or the outcome of a
// message that waited for the bind and was sent afterwards. The message was
// left pending with its hold, and this settles which way it went.
type LateSubmit struct {
	MessageID  string
	TenantID   string
	CreatedAt  time.Time
	Carrier    string
	Accepted   bool
	CarrierRef string
	ErrorCode  string
}

// submitEach satisfies the batching in Connector for carriers that have no
// batch endpoint — both RCS gateways send one message per request.
//
// Concurrency is bounded because these carriers throttle per ACCOUNT, not per
// message: Airtel returns 429 for the whole customer id at 40 TPS by default.
// One campaign fanning out unbounded would stop every other tenant on the same
// deployment from sending, so the limit here is deliberately conservative.
//
// Only a gateway called directly uses this: the environment-configured
// carrier and tests. Accounts behind the RCSRouter are paced, bounded and
// retried per ACCOUNT instead (rcs_account.go, rcs_slots.go), which is what
// lets one campaign use the whole contract and no number of them exceed it.
//
// A failure becomes a rejected receipt rather than an error, because the batch
// as a whole did not fail — one message did, and the caller has to be able to
// tell those apart to know whether money moved.
func submitEach(ctx context.Context, send func(context.Context, Submission) Receipt, submissions []Submission) ([]Receipt, error) {
	const workers = 8

	receipts := make([]Receipt, len(submissions))
	jobs := make(chan int)

	var wg sync.WaitGroup
	for i := 0; i < workers && i < len(submissions); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				receipts[index] = send(ctx, submissions[index])
			}
		}()
	}

	go func() {
		defer close(jobs)
		for i := range submissions {
			select {
			case jobs <- i:
			case <-ctx.Done():
				return
			}
		}
	}()
	wg.Wait()

	// A cancelled context leaves zero-valued receipts behind, which would read
	// as "carrier declined" — a silent, wrong, and expensive answer.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return receipts, nil
}
