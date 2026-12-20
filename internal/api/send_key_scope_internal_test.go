package api

import (
	"context"
	"testing"
	"time"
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

// Shutdown waits for keyed sends to store their outcome, and no longer than
// it was told to (review 2026-12-20, finding 4).
func TestShutdownWaitsForKeyedSendsInFlight(t *testing.T) {
	s := &Server{}
	if left := s.WaitKeyedSends(time.Second); left != 0 {
		t.Fatalf("nothing in flight, %d reported", left)
	}
	s.keyedSends.Add(1)
	go func() { time.Sleep(50 * time.Millisecond); s.keyedSends.Add(-1) }()
	start := time.Now()
	if left := s.WaitKeyedSends(5 * time.Second); left != 0 {
		t.Fatalf("%d still in flight after it finished", left)
	}
	if waited := time.Since(start); waited < 40*time.Millisecond {
		t.Fatalf("returned after %v, before the send finished", waited)
	}
	s.keyedSends.Add(1)
	if left := s.WaitKeyedSends(30 * time.Millisecond); left != 1 {
		t.Fatalf("a stuck send reported %d, want 1 after the timeout", left)
	}
}
