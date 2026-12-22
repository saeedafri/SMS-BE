package api

import (
	"context"
	"errors"
	"time"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/platform/resilience"
	"github.com/saeedafri/sms-be/internal/store"
)

// Carrier template status poll.
//
// A carrier's decision on a template reaches Relay by webhook. Airtel's
// TEMPLATE_APPROVED is not registered yet (it is registered by email to
// Airtel, not by API), and any webhook can be missed, so a template approved
// at Airtel stayed `pending` here and every send on it was refused
// carrier_template_not_approved. This asks the carrier, through its own status
// call (Airtel's Fetch Template, RCS API v2.1 p.35), about every template
// still pending, and applies the answer through the same decision the webhook
// makes.

const (
	// carrierTemplatePollEvery: Airtel's review takes up to 24 hours, so ten
	// minutes is prompt enough and costs a handful of calls an hour.
	carrierTemplatePollEvery = 10 * time.Minute
	// carrierTemplatePollBatch bounds one tick. The calls share the Airtel
	// customer id's 40 a second with sending, and pending templates are few.
	carrierTemplatePollBatch = 200
	// carrierTemplateStatusTimeout bounds one status call.
	carrierTemplateStatusTimeout = 15 * time.Second
)

// StartCarrierTemplatePoller runs PollCarrierTemplates every ten minutes until
// ctx ends, supervised like every other worker (a panic is logged, recorded
// and retried next tick). Returns at once.
func (s *Server) StartCarrierTemplatePoller(ctx context.Context) {
	go resilience.Supervise(ctx, "carrier-template-poll", carrierTemplatePollEvery, s.Logger,
		func(name string) {
			if s.Metrics != nil {
				s.Metrics.RecordIncident("worker_panic", name)
			}
		},
		s.PollCarrierTemplates)
}

// PollCarrierTemplates is one pass: every template a carrier has not decided
// on, asked about once. A failure on one template is logged and the next is
// asked; only failing to read the list is an error.
func (s *Server) PollCarrierTemplates(ctx context.Context) error {
	if s.OperatorDB == nil {
		return nil
	}
	pending, err := store.ListPendingCarrierTemplates(ctx, s.OperatorDB, carrierTemplatePollBatch)
	if err != nil {
		return err
	}
	if len(pending) == 0 {
		return nil
	}
	decided := s.pollCarrierTemplatesOnce(ctx, pending, s.templateRegistrar,
		s.applyCarrierTemplateDecision)
	s.Logger.Info("carrier template poll", "pending", len(pending), "decided", decided)
	return nil
}

// pollCarrierTemplatesOnce asks about each pending template and applies every
// decided answer, returning how many were decided. Its lookups are parameters
// so the decisions can be tested without a database or a carrier.
func (s *Server) pollCarrierTemplatesOnce(ctx context.Context, pending []store.PendingCarrierTemplate,
	registrarFor func(vendor, carrierAgentID string) (connector.RCSTemplateRegistrar, bool),
	apply func(context.Context, connector.RCSEvent)) int {

	decided := 0
	for _, template := range pending {
		if ctx.Err() != nil {
			break
		}
		log := s.Logger.With("vendor", template.Vendor, "carrier_template", template.CarrierTemplateID)
		if template.CarrierAgentID == "" {
			// A carrier scopes a template to one agent and its status call
			// names it. The sender's agent is no longer launched there, so
			// there is nothing to ask under.
			log.Debug("pending carrier template has no launched agent to ask under")
			continue
		}
		registrar, ok := registrarFor(template.Vendor, template.CarrierAgentID)
		if !ok {
			continue // no integration for this vendor on this deployment
		}
		callCtx, cancel := context.WithTimeout(ctx, carrierTemplateStatusTimeout)
		answer, err := registrar.TemplateStatus(callCtx, template.CarrierAgentID, template.CarrierTemplateID)
		cancel()
		if errors.Is(err, connector.ErrTemplateRegistrationManual) {
			continue // Vi: no status API; its codes are attached already approved
		}
		if err != nil {
			log.Warn("carrier template status could not be read", "error", err)
			continue
		}
		if answer.CarrierTemplateID != "" && answer.CarrierTemplateID != template.CarrierTemplateID {
			log.Warn("carrier answered about a different template; not applied",
				"answered", answer.CarrierTemplateID)
			continue
		}
		if answer.Status != connector.RCSTemplateApproved && answer.Status != connector.RCSTemplateRejected {
			continue // still under review
		}
		apply(ctx, connector.RCSEvent{
			Kind: connector.RCSEventTemplate, Vendor: template.Vendor, Raw: "STATUS_POLL",
			CarrierTemplateID: template.CarrierTemplateID, AgentID: template.CarrierAgentID,
			TemplateStatus: answer.Status, RejectionReason: answer.RejectionReason,
			OccurredAt: time.Now().UTC(),
		})
		decided++
	}
	return decided
}

// templateRegistrar is the gateway that can answer for a template registered
// with vendor under carrierAgentID: the account that serves that agent, else
// the carrier's first account, which is where RegisterTemplateWithCarrier
// submits.
func (s *Server) templateRegistrar(vendor, carrierAgentID string) (connector.RCSTemplateRegistrar, bool) {
	carrier := connector.RCSIntegrations[vendor]
	if carrier == "" {
		return nil, false
	}
	if s.RCS != nil {
		if gateway, ok := s.RCS.ForAgent(carrier, carrierAgentID); ok {
			if registrar, ok := gateway.(connector.RCSTemplateRegistrar); ok && registrar.Vendor() == vendor {
				return registrar, true
			}
		}
	}
	registrar, ok := s.rcsCheckers()[carrier].(connector.RCSTemplateRegistrar)
	if !ok || registrar.Vendor() != vendor {
		return nil, false
	}
	return registrar, true
}
