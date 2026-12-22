package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/store"
)

// stubRegistrar answers TemplateStatus from a table, as a carrier would.
type stubRegistrar struct {
	vendor  string
	answers map[string]connector.RCSTemplateRegistration
	errs    map[string]error
	asked   []string // "agent/template"
}

func (r *stubRegistrar) Vendor() string { return r.vendor }

func (r *stubRegistrar) RegisterTemplate(context.Context, string,
	connector.RCSTemplateSpec) (connector.RCSTemplateRegistration, error) {
	return connector.RCSTemplateRegistration{}, errors.New("not used")
}

func (r *stubRegistrar) TemplateStatus(_ context.Context, agentID,
	carrierTemplateID string) (connector.RCSTemplateRegistration, error) {
	r.asked = append(r.asked, agentID+"/"+carrierTemplateID)
	if err := r.errs[carrierTemplateID]; err != nil {
		return connector.RCSTemplateRegistration{}, err
	}
	return r.answers[carrierTemplateID], nil
}

// A template approved at Airtel stays pending in Relay when the
// TEMPLATE_APPROVED webhook is missed (it is not even registered today). The
// poll asks Airtel and applies the answer through the same decision the
// webhook makes.
func TestThePollAppliesTheCarriersDecisionAsTheWebhookWould(t *testing.T) {
	airtel := &stubRegistrar{vendor: "airtel",
		answers: map[string]connector.RCSTemplateRegistration{
			"T-approved": {CarrierTemplateID: "T-approved", Status: connector.RCSTemplateApproved},
			"T-rejected": {CarrierTemplateID: "T-rejected", Status: connector.RCSTemplateRejected,
				RejectionReason: "Variables should be separated by spaces!!"},
			"T-pending": {CarrierTemplateID: "T-pending", Status: connector.RCSTemplatePending},
		},
		errs: map[string]error{"T-broken": errors.New("airtel rcs: http 500: down")},
	}
	vi := &stubRegistrar{vendor: "vi", errs: map[string]error{
		"V-1": connector.ErrTemplateRegistrationManual}}

	pending := []store.PendingCarrierTemplate{
		{Vendor: "airtel", CarrierTemplateID: "T-approved", CarrierAgentID: "agent_a"},
		{Vendor: "airtel", CarrierTemplateID: "T-broken", CarrierAgentID: "agent_a"},
		{Vendor: "airtel", CarrierTemplateID: "T-rejected", CarrierAgentID: "agent_b"},
		{Vendor: "airtel", CarrierTemplateID: "T-pending", CarrierAgentID: "agent_a"},
		// No agent launched on the carrier: nothing to ask under.
		{Vendor: "airtel", CarrierTemplateID: "T-noagent", CarrierAgentID: ""},
		// Vi has no status API.
		{Vendor: "vi", CarrierTemplateID: "V-1", CarrierAgentID: "vi_bot"},
		// No integration for this vendor on this deployment.
		{Vendor: "trustsignal", CarrierTemplateID: "TS-1", CarrierAgentID: "bot"},
	}
	registrars := map[string]connector.RCSTemplateRegistrar{"airtel": airtel, "vi": vi}

	var applied []connector.RCSEvent
	s := &Server{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	decided := s.pollCarrierTemplatesOnce(context.Background(), pending,
		func(vendor, _ string) (connector.RCSTemplateRegistrar, bool) {
			registrar, ok := registrars[vendor]
			return registrar, ok
		},
		func(_ context.Context, event connector.RCSEvent) { applied = append(applied, event) })

	if decided != 2 || len(applied) != 2 {
		t.Fatalf("decided %d, applied %v; want the approval and the rejection", decided, applied)
	}
	approved, rejected := applied[0], applied[1]
	if approved.Kind != connector.RCSEventTemplate || approved.Vendor != "airtel" ||
		approved.CarrierTemplateID != "T-approved" || approved.TemplateStatus != connector.RCSTemplateApproved {
		t.Errorf("approval applied as %+v", approved)
	}
	if rejected.CarrierTemplateID != "T-rejected" || rejected.TemplateStatus != connector.RCSTemplateRejected ||
		rejected.RejectionReason != "Variables should be separated by spaces!!" {
		t.Errorf("rejection applied as %+v", rejected)
	}
	// Asked under the agent the template was registered under; the template
	// with no agent was not asked about at all.
	want := []string{"agent_a/T-approved", "agent_a/T-broken", "agent_b/T-rejected", "agent_a/T-pending"}
	if len(airtel.asked) != len(want) {
		t.Fatalf("airtel asked %v, want %v", airtel.asked, want)
	}
	for i := range want {
		if airtel.asked[i] != want[i] {
			t.Errorf("airtel asked %v, want %v", airtel.asked, want)
			break
		}
	}
}

// The carrier answering with a different template id than the one asked
// about is not applied: the decision would land on the wrong template.
func TestThePollIgnoresAnAnswerAboutAnotherTemplate(t *testing.T) {
	airtel := &stubRegistrar{vendor: "airtel", answers: map[string]connector.RCSTemplateRegistration{
		"T-1": {CarrierTemplateID: "T-other", Status: connector.RCSTemplateApproved}}}
	var applied int
	s := &Server{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	s.pollCarrierTemplatesOnce(context.Background(),
		[]store.PendingCarrierTemplate{{Vendor: "airtel", CarrierTemplateID: "T-1", CarrierAgentID: "a"}},
		func(string, string) (connector.RCSTemplateRegistrar, bool) { return airtel, true },
		func(context.Context, connector.RCSEvent) { applied++ })
	if applied != 0 {
		t.Errorf("applied %d decisions about a template that was not asked about", applied)
	}
}

// With no operator pool there is nothing to read or write: the tick is a
// no-op, not an error that would fill the log every ten minutes.
func TestThePollWithoutAnOperatorPoolDoesNothing(t *testing.T) {
	s := &Server{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if err := s.PollCarrierTemplates(context.Background()); err != nil {
		t.Errorf("PollCarrierTemplates = %v, want nil", err)
	}
}
