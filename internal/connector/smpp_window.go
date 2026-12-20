package connector

import (
	"math"
	"time"
)

// SMPPExpectedResponse is the submit_sm_resp time a bind's window is planned
// against. Relay measured 30 ms against a fake SMSC (hardening REPORT.md:69);
// a real Indian operator scrubs every message against DLT inline before it
// answers, so 100 ms is the planning figure (carrier-apis.md §1, "DLT
// scrubbing"; §2, "Per-bind check").
const SMPPExpectedResponse = 100 * time.Millisecond

// SMPPWindowCeiling is the most submits a second one bind can carry with this
// window when each answer takes response: window ÷ response time. A bind
// never goes faster, whatever TPS the operator granted. Window 10 at 100 ms
// is 100/s, a fifth of the 500-600 TPS Airtel grants per bind (Airtel's
// reply, 20 Dec 2026).
func SMPPWindowCeiling(window int, response time.Duration) int {
	if window <= 0 || response <= 0 {
		return 0
	}
	return int(float64(window) / response.Seconds())
}

// SMPPWindowNeeded is the smallest window that lets a bind reach maxTPS when
// each answer takes response: TPS × response time, rounded up. 600 TPS at
// 100 ms needs 60; 1,000 at 100 ms needs 100.
func SMPPWindowNeeded(maxTPS int, response time.Duration) int {
	return int(math.Ceil(float64(maxTPS) * response.Seconds()))
}
