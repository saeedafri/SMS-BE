package connector

import (
	"testing"
	"time"
)

// A bind's ceiling is window ÷ response time, whatever TPS the operator
// granted (carrier-apis.md §1 "Window").
func TestAnSMPPBindsCeilingIsItsWindowOverTheResponseTime(t *testing.T) {
	for _, tc := range []struct {
		window   int
		response time.Duration
		ceiling  int
	}{
		{10, 100 * time.Millisecond, 100}, // the schema default
		{10, 30 * time.Millisecond, 333},
		{100, 30 * time.Millisecond, 3333}, // the measured hardening run
		{64, 100 * time.Millisecond, 640},
		{0, 100 * time.Millisecond, 0},
	} {
		if got := SMPPWindowCeiling(tc.window, tc.response); got != tc.ceiling {
			t.Errorf("window %d at %v = %d/s, want %d", tc.window, tc.response, got, tc.ceiling)
		}
	}
	if SMPPWindowNeeded(600, 100*time.Millisecond) != 60 || SMPPWindowNeeded(1000, 100*time.Millisecond) != 100 {
		t.Error("window needed for 600 and 1,000 TPS at 100 ms is not 60 and 100")
	}
}
