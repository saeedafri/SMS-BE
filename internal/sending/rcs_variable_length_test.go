package sending_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/domain/messaging"
	"github.com/saeedafri/sms-be/internal/sending"
	"github.com/saeedafri/sms-be/internal/store"
)

// Airtel refuses a template variable over 30 characters (validation error
// #15), but only after accepting the send, as a late INTERNAL_ERROR webhook.
// Every send path refuses it first, before money is held and before Airtel
// is called: the single send, the batched one and a campaign page.
func TestAnAirtelVariableOverThirtyCharactersIsRefusedOnEveryPath(t *testing.T) {
	for _, batched := range []bool{false, true} {
		name := "unbatched"
		if batched {
			name = "batched"
		}
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			carrier := &recordingCarrier{}
			f.service.Carriers = connector.Registry{Default: f.service.Connector,
				ByChannel: map[string]connector.Connector{"RCS": carrier}}
			if batched {
				// Not f.withCoalescer(): its batch service carries no
				// Carriers, so every RCS send in the batch went to the
				// sandbox, where no carrier limit applies, and this passed
				// for the wrong reason. The API's batch service has them
				// (Server.rawSendingService).
				coalescer := sending.NewCoalescer(func(context.Context) *sending.Service {
					return &sending.Service{DB: f.service.DB, ClickHouse: f.service.ClickHouse,
						Connector: f.service.Connector, Carriers: f.service.Carriers}
				})
				coalescer.Start()
				t.Cleanup(coalescer.Stop)
				f.service.Coalescer = coalescer
			}
			senderID := f.seedApprovedSender("RCSLEN", "RCS")
			templateID := f.seedCarrierApprovedRCSTemplate(senderID)

			result, err := f.service.Send(context.Background(), f.identity, sending.SendRequest{
				SenderID: senderID, TemplateID: &templateID, Msisdn: "+919820000031",
				Variables: map[string]string{"first_name": strings.Repeat("x", 31)},
			})
			if !errors.Is(err, messaging.ErrCarrierVariableTooLong) ||
				result.FailureCode != "variable_too_long" {
				t.Fatalf("31 characters: %v (%q), want variable_too_long", err, result.FailureCode)
			}
			if len(carrier.submissions) != 0 {
				t.Fatalf("Airtel was sent %d messages, want none", len(carrier.submissions))
			}

			result, err = f.service.Send(context.Background(), f.identity, sending.SendRequest{
				SenderID: senderID, TemplateID: &templateID, Msisdn: "+919820000032",
				Variables: map[string]string{"first_name": strings.Repeat("x", 30)},
			})
			if err != nil || len(carrier.submissions) != 1 {
				t.Fatalf("30 characters: %v (%q), %d submissions; want it sent",
					err, result.FailureCode, len(carrier.submissions))
			}
		})
	}

	t.Run("campaign", func(t *testing.T) {
		f := newFixture(t)
		ctx := context.Background()
		carrier := &recordingCarrier{}
		f.service.Carriers = connector.Registry{Default: f.service.Connector,
			ByChannel: map[string]connector.Connector{"RCS": carrier}}
		senderID := f.seedApprovedSender("RCSLENC", "RCS")
		templateID := f.seedCarrierApprovedRCSTemplate(senderID)
		listID := f.seedListWithNamedContacts(map[string]string{
			"919820000041": strings.Repeat("x", 31),
			"919820000042": "Priya",
		})
		campaign, err := store.GetCampaign(ctx, f.service.DB, f.identity,
			f.seedRCSCampaign(senderID, templateID, listID))
		if err != nil {
			t.Fatalf("load campaign: %v", err)
		}
		if _, _, err := f.service.LaunchCampaign(ctx, f.identity, campaign); err != nil {
			t.Fatalf("launch: %v", err)
		}
		if len(carrier.submissions) != 1 || carrier.submissions[0].Msisdn != "+919820000042" {
			t.Fatalf("Airtel was sent %d messages, want only the contact whose name fits",
				len(carrier.submissions))
		}
	})
}
