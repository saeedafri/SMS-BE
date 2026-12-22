package sending

import (
	"testing"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/domain/messaging"
	"github.com/saeedafri/sms-be/internal/store"
)

const (
	basicBilling = `{"billable":true,"category":"BASIC_MESSAGE"}`
	convBilling  = `{"billable":true,"category":"A2P_CONVERSATION","conversationId":"c1"}`
)

func acceptedRCS() store.MessageRecord {
	ref := "r1"
	return store.MessageRecord{ID: uuid.New(), TenantID: uuid.New(), Channel: "RCS", Carrier: "AIRTEL",
		Status: string(messaging.StateAccepted), CarrierRef: &ref, CostMinor: 12, Currency: "INR", Version: 2}
}

// The billing on a delivery report lands on the settled row.
func TestTheCarriersBillingIsKeptWhenAMessageSettles(t *testing.T) {
	change, ok := settlementFor(acceptedRCS(), connector.DeliveryReport{CarrierRef: "r1", Delivered: true,
		ProviderBilling: basicBilling}, messaging.StateDelivered)
	if !ok || change.record.ProviderBilling == nil || *change.record.ProviderBilling != basicBilling {
		t.Fatalf("settled = %+v (ok %v), want provider_billing %s", change.record, ok, basicBilling)
	}
}

// Airtel re-categorises a message already delivered: once the user replies
// and the agent answers, the first message's BILLING_CATEGORY_UPDATE moves it
// from BASIC_MESSAGE to A2P_CONVERSATION (v2.1 p.61). The status does not
// move, the money does not move, and the row records the new category.
func TestALaterBillingCategoryIsRecordedOnADeliveredMessage(t *testing.T) {
	delivered, ok := settlementFor(acceptedRCS(), connector.DeliveryReport{CarrierRef: "r1", Delivered: true,
		ProviderBilling: basicBilling}, messaging.StateDelivered)
	if !ok {
		t.Fatal("delivery did not settle")
	}
	update, ok := settlementFor(delivered.record, connector.DeliveryReport{CarrierRef: "r1", Delivered: true,
		ProviderBilling: convBilling}, messaging.StateDelivered)
	if !ok {
		t.Fatal("a changed billing category on a delivered message was dropped")
	}
	if !update.billingOnly || update.release != 0 || update.record.Status != "delivered" ||
		update.record.CostMinor != 12 || update.record.Version != delivered.record.Version+1 {
		t.Fatalf("update = %+v, want billing only: delivered, charged 12, next version", update)
	}
	if *update.record.ProviderBilling != convBilling {
		t.Errorf("provider_billing = %s, want %s", *update.record.ProviderBilling, convBilling)
	}
	write := update.write(store.Identity{TenantID: update.record.TenantID})
	if len(write.Records) != 1 || len(write.Rollups) != 0 || len(write.Events) != 0 {
		t.Errorf("write = %d rows, %d events, %d rollups; want the row alone",
			len(write.Records), len(write.Events), len(write.Rollups))
	}

	// A replay of the same category changes nothing.
	if _, ok := settlementFor(update.record, connector.DeliveryReport{CarrierRef: "r1", Delivered: true,
		ProviderBilling: convBilling}, messaging.StateDelivered); ok {
		t.Error("a replayed billing category wrote another version")
	}
	// A report with no billing never blanks what is there.
	if _, ok := settlementFor(update.record, connector.DeliveryReport{CarrierRef: "r1", Delivered: true},
		messaging.StateDelivered); ok {
		t.Error("a report with no billing moved a delivered message")
	}
}

// A read receipt carries its billing too, and keeps it.
func TestAReadReceiptKeepsItsBilling(t *testing.T) {
	delivered, _ := settlementFor(acceptedRCS(), connector.DeliveryReport{CarrierRef: "r1", Delivered: true},
		messaging.StateDelivered)
	read, ok := settlementFor(delivered.record, connector.DeliveryReport{CarrierRef: "r1", Delivered: true,
		Read: true, ProviderBilling: convBilling}, messaging.StateDelivered)
	if !ok || !read.read || read.record.ProviderBilling == nil || *read.record.ProviderBilling != convBilling {
		t.Fatalf("read = %+v (ok %v), want read_at and provider_billing", read, ok)
	}
}
