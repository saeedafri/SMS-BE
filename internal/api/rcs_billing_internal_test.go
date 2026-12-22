package api

import (
	"testing"

	"github.com/saeedafri/sms-be/internal/connector"
)

// An Airtel delivery webhook's billing category travels on the receipt to
// messages.provider_billing, as Meta's pricing does for WhatsApp, so Airtel's
// invoice can be reconciled message by message.
func TestAnRCSDeliveryReportCarriesTheCarriersBilling(t *testing.T) {
	event, err := connector.ParseAirtelWebhook([]byte(`{"messageId": "m-1",
		"msgStream": "OUTBOUND", "eventType": "DELIVERED",
		"systemMetadata": {"BillingInfo": {"billingCategory": "BASIC_MESSAGE"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	report := rcsDeliveryReport(event)
	if report.ProviderBilling != `{"billable":true,"category":"BASIC_MESSAGE"}` {
		t.Errorf("ProviderBilling = %q", report.ProviderBilling)
	}
	if empty := rcsDeliveryReport(connector.RCSEvent{CarrierRef: "m-2", Delivered: true}); empty.ProviderBilling != "" {
		t.Errorf("no billing said, ProviderBilling = %q; want empty", empty.ProviderBilling)
	}
}
