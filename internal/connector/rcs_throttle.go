package connector

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// rcsThrottle is a carrier's "slow down" with the wait it asked for. It
// matches ErrRCSThrottled, so every caller that already tells throttling from
// failure (capability checks, reachability) keeps working unchanged.
type rcsThrottle struct{ after time.Duration }

func (e rcsThrottle) Error() string        { return ErrRCSThrottled.Error() }
func (e rcsThrottle) Is(target error) bool { return target == ErrRCSThrottled }

// throttleWait is the wait a throttle error asked for, zero when none.
func throttleWait(err error) time.Duration {
	var throttle rcsThrottle
	if errors.As(err, &throttle) {
		return throttle.after
	}
	return 0
}

// maxRetryAfter caps what a carrier's Retry-After can make us wait. A header
// of an hour would park a message far past any useful delivery time; the
// retry window (rcsRetryHorizon) is the real bound, this only stops one
// answer from spending all of it.
const maxRetryAfter = 5 * time.Minute

// retryAfter reads a Retry-After header (RFC 9110 §10.2.3): a number of
// seconds or an HTTP date. Zero when absent, unreadable or in the past.
// None of the Indian carriers' documents promise the header (Airtel IQ v2.1
// p.66 shows a bare 429 body; Vi PDF p.66 the same), but Google's RBM front
// end and generic gateways send it, and honouring it is free.
func retryAfter(header http.Header, now time.Time) time.Duration {
	value := strings.TrimSpace(header.Get("Retry-After"))
	if value == "" {
		return 0
	}
	var wait time.Duration
	if seconds, err := strconv.Atoi(value); err == nil {
		wait = time.Duration(seconds) * time.Second
	} else if at, err := http.ParseTime(value); err == nil {
		wait = at.Sub(now)
	}
	if wait <= 0 {
		return 0
	}
	return min(wait, maxRetryAfter)
}

// throttledReceipt is the receipt for a throttled send.
func throttledReceipt(messageID string, wait time.Duration) Receipt {
	return Receipt{MessageID: messageID, ErrorCode: RCSThrottled, RetryAfter: wait}
}
