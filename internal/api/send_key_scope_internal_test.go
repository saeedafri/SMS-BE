package api

import (
	"context"
	"testing"
)

// Test and live keys never share an idempotency scope, and live keeps the
// scope claims were made under before the split (review 2026-12-20, finding 3).
func TestSendKeyScopeSeparatesTestFromLive(t *testing.T) {
	live := context.WithValue(context.Background(), environmentKey{}, "live")
	test := context.WithValue(context.Background(), environmentKey{}, "test")
	session := context.Background()
	if got := sendKeyScope(live); got != "messages.send" {
		t.Errorf("live scope = %q, want the pre-split messages.send", got)
	}
	if got := sendKeyScope(session); got != "messages.send" {
		t.Errorf("session scope = %q, want live's", got)
	}
	if got := sendKeyScope(test); got == sendKeyScope(live) {
		t.Errorf("test and live share the scope %q", got)
	}
}
