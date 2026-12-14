package api_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/store"
)

// VIDEOCON sent its code sheets on 14 December 2026. A receipt from it is
// explained by its own code, read from the err value with or without leading
// zeros, and the same err from another operator keeps the generic answer.
func TestAVideoconReceiptIsExplainedByItsOwnCode(t *testing.T) {
	t.Parallel()
	h := newSendHarness(t)
	tenant := h.newAccount("owner")
	conn, err := h.server.ClickHouse.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	failed := func(carrier, code string) uuid.UUID {
		id, now := uuid.New(), time.Now().UTC()
		if err := store.InsertMessages(context.Background(), conn, []store.MessageRecord{{
			TenantID: tenant.TenantID, ID: id, Channel: "SMS", Country: "IN", SenderHeader: "TESTER",
			Msisdn: "+919876543210", Status: "undelivered", ErrorCode: &code, Carrier: carrier,
			FraudFlag: "none", Segments: 1, Currency: "INR", CreatedAt: now, UpdatedAt: now, Version: 1,
		}}); err != nil {
			t.Fatal(err)
		}
		return id
	}

	for _, tc := range []struct{ carrier, raw, code, layer string }{
		{"VIDEOCON", "UNDELIV:5307", "template_body_mismatch", "sender_setup"},
		{"VIDEOCON", "UNDELIV:027", "handset_unreachable", "handset"},
		{"VIDEOCON", "REJECTD:5312", "dlt_variable_too_long", "sender_setup"},
		{"VIDEOCON", "UNDELIV:069", "recipient_flooding", "carrier"},
		{"VIDEOCON", "REJECTD:642", "dlt_chain_invalid", "sender_setup"},
		{"JIO", "UNDELIV:5307", "carrier_undelivered", "carrier"},
	} {
		got := h.logged(tenant, failed(tc.carrier, tc.raw)).Failure
		if got.Code != tc.code || got.Layer == nil || *got.Layer != tc.layer {
			t.Errorf("%s %s = %s (%v), want %s (%s)", tc.carrier, tc.raw, got.Code, got.Layer,
				tc.code, tc.layer)
		}
	}
}

// Every code in VIDEOCON's sheets has a rule a customer can act on.
func TestEveryVideoconCodeHasAPlainRule(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	rules, err := store.FailureRules(context.Background(), h.pool)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, rule := range rules {
		if rule.Vendor == nil || *rule.Vendor != "videocon" {
			continue
		}
		count++
		if rule.Source != "smpp_receipt" || rule.Title == "" || rule.Fix == nil || *rule.Fix == "" {
			t.Errorf("rule %s is incomplete: %+v", rule.ID, rule)
		}
	}
	if count != 173 {
		t.Errorf("%d VIDEOCON rules, want 173", count)
	}
}
