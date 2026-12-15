package api_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/store"
)

// AIRTEL sent its code sheet on 15 December 2026. A submit_sm_resp code is
// matched as the hex command_status we store; a receipt code by its err value,
// under REJECTD or REJECTED; and the same err from another operator keeps the
// generic answer.
func TestAnAirtelFailureIsExplainedByItsOwnCode(t *testing.T) {
	t.Parallel()
	h := newSendHarness(t)
	tenant := h.newAccount("owner")
	conn, err := h.server.ClickHouse.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	failed := func(carrier, status, code string) uuid.UUID {
		id, now := uuid.New(), time.Now().UTC()
		if err := store.InsertMessages(context.Background(), conn, []store.MessageRecord{{
			TenantID: tenant.TenantID, ID: id, Channel: "SMS", Country: "IN", SenderHeader: "TESTER",
			Msisdn: "+919876543210", Status: status, ErrorCode: &code, Carrier: carrier,
			FraudFlag: "none", Segments: 1, Currency: "INR", CreatedAt: now, UpdatedAt: now, Version: 1,
		}}); err != nil {
			t.Fatal(err)
		}
		return id
	}

	for _, tc := range []struct{ carrier, status, raw, code, layer string }{
		{"AIRTEL", "undelivered", "REJECTD:611", "dlt_entity_invalid", "sender_setup"},
		{"AIRTEL", "undelivered", "REJECTED:0600", "carrier_system_error", "carrier"},
		{"AIRTEL", "undelivered", "REJECTD:701", "url_not_whitelisted", "regulator"},
		{"AIRTEL", "undelivered", "REJECTD:001", "message_format_rejected", "ours"},
		{"AIRTEL", "undelivered", "REJECTD:812", "dlt_chain_invalid", "sender_setup"},
		{"AIRTEL", "carrier_rejected", "0x00002341", "dlt_ids_missing", "regulator"},
		{"AIRTEL", "carrier_rejected", "0x0000236D", "message_format_rejected", "ours"},
		{"JIO", "undelivered", "REJECTD:001", "carrier_rejected", "carrier"},
		{"AIRTEL", "undelivered", "REJECTED:999", "carrier_rejected", "carrier"},
	} {
		got := h.logged(tenant, failed(tc.carrier, tc.status, tc.raw)).Failure
		if got.Code != tc.code || got.Layer == nil || *got.Layer != tc.layer {
			t.Errorf("%s %s = %s (%v), want %s (%s)", tc.carrier, tc.raw, got.Code, got.Layer,
				tc.code, tc.layer)
		}
	}
}

// Every code in AIRTEL's sheet, and every RCS code its connector names, has a
// rule a customer can act on.
func TestEveryAirtelCodeHasAPlainRule(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	rules, err := store.FailureRules(context.Background(), h.pool)
	if err != nil {
		t.Fatal(err)
	}
	sms, rcs := 0, 0
	for _, rule := range rules {
		switch {
		case rule.Vendor != nil && *rule.Vendor == "airtel":
			sms++
		case strings.HasPrefix(rule.ID, "fr-rcs-"):
			rcs++
		default:
			continue
		}
		if rule.Title == "" || rule.Fix == nil || *rule.Fix == "" {
			t.Errorf("rule %s is incomplete: %+v", rule.ID, rule)
		}
	}
	if sms != 135 || rcs != 8 {
		t.Errorf("%d AIRTEL SMS rules and %d RCS rules, want 135 and 8", sms, rcs)
	}
}
