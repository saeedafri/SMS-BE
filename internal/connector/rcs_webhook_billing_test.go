package connector

import (
	"encoding/json"
	"testing"
)

// Every Airtel webhook carries systemMetadata.BillingInfo.billingCategory
// (RCS API v2.1, p.8 and p.53-62): how Airtel will bill that message. Kept so
// Airtel's invoice (basic vs single vs conversation) can be reconciled.
// Payloads from the document's own samples.

func TestAirtelBillingCategoryIsParsedFromADeliveryEvent(t *testing.T) {
	event, err := ParseAirtelWebhook([]byte(`{
	    "messageId": "01krn23vv7xw97x6ph3ryxkky3",
	    "agentId": "airtel_iq_xxxx_xxxxxx_agent",
	    "msisdn": "+9198200xxxxx",
	    "msgStream": "OUTBOUND",
	    "eventType": "READ",
	    "sendTime": "2026-05-15T05:35:29.834548Z",
	    "systemMetadata": {
	        "BillingInfo": {
	            "convStartTime": "2026-05-14T12: 52: 10.179Z",
	            "conversationId": "01krn29kt4vhta67c0mv2ssw5q",
	            "billingCategory": "A2P_CONVERSATION"
	        }
	    }
	}`))
	if err != nil {
		t.Fatalf("ParseAirtelWebhook: %v", err)
	}
	if event.BillingCategory != "A2P_CONVERSATION" {
		t.Errorf("BillingCategory = %q, want A2P_CONVERSATION", event.BillingCategory)
	}
	if event.ConversationID != "01krn29kt4vhta67c0mv2ssw5q" {
		t.Errorf("ConversationID = %q", event.ConversationID)
	}
	var billing struct {
		Billable       bool   `json:"billable"`
		Category       string `json:"category"`
		ConversationID string `json:"conversationId"`
	}
	if err := json.Unmarshal([]byte(event.ProviderBilling()), &billing); err != nil {
		t.Fatalf("ProviderBilling() = %q: %v", event.ProviderBilling(), err)
	}
	if !billing.Billable || billing.Category != "A2P_CONVERSATION" ||
		billing.ConversationID != "01krn29kt4vhta67c0mv2ssw5q" {
		t.Errorf("ProviderBilling = %+v", billing)
	}
}

func TestAirtelValidationErrorIsNotBillable(t *testing.T) {
	event, err := ParseAirtelWebhook([]byte(`{
	    "messageId": "01kt997fm9ms2gx54t2chrgqq7",
	    "msgStream": "OUTBOUND",
	    "messageContent": null,
	    "eventType": "INTERNAL_ERROR",
	    "sendTime": "2026-06-04T12:20:17.107781424Z",
	    "systemMetadata": {"BillingInfo": {"billingCategory": "NO_CATEGORY"}},
	    "error": {"errorMessage": "XXXXX", "errorType": "VALIDATION_ERROR"}
	}`))
	if err != nil {
		t.Fatalf("ParseAirtelWebhook: %v", err)
	}
	if event.BillingCategory != "NO_CATEGORY" {
		t.Fatalf("BillingCategory = %q, want NO_CATEGORY", event.BillingCategory)
	}
	var billing map[string]any
	if err := json.Unmarshal([]byte(event.ProviderBilling()), &billing); err != nil {
		t.Fatalf("ProviderBilling: %v", err)
	}
	if billing["billable"] != false || billing["category"] != "NO_CATEGORY" {
		t.Errorf("ProviderBilling = %v, want not billable, NO_CATEGORY", billing)
	}
	if _, has := billing["conversationId"]; has {
		t.Errorf("an empty conversation id should be left out: %v", billing)
	}
}

// No billing block, as on Vi's events or an older Airtel payload: nothing is
// recorded, so a message's existing billing is never blanked.
func TestNoBillingCategoryMeansNoProviderBilling(t *testing.T) {
	event, err := ParseAirtelWebhook([]byte(`{"messageId": "m1", "eventType": "DELIVERED"}`))
	if err != nil {
		t.Fatalf("ParseAirtelWebhook: %v", err)
	}
	if event.BillingCategory != "" || event.ProviderBilling() != "" {
		t.Errorf("BillingCategory %q, ProviderBilling %q; want both empty",
			event.BillingCategory, event.ProviderBilling())
	}
}
