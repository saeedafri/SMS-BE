package api

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/saeedafri/sms-be/internal/connector"
)

// review-sendpath-money finding 1: with ClickHouse unreachable the sending
// service is nil, and applying a late outcome through it dereferenced nil in a
// goroutine with no recover — the whole control-api died. It must come back
// as an error the loop retries, not a panic.
func TestALateOutcomeWithoutClickHouseIsRetriedNotACrash(t *testing.T) {
	s := &Server{Connector: connector.NewSandbox(0)} // no ClickHouse configured
	err := s.applyLateBatch(context.Background(), []connector.LateSubmit{{MessageID: "m1", Accepted: true}})
	if !errors.Is(err, errLateRetry) {
		t.Fatalf("err = %v, want errLateRetry", err)
	}
	if !errors.Is(err, errClickHouseUnavailable) {
		t.Errorf("err = %v, want it to name ClickHouse", err)
	}
}

func TestLateRetryDelayBacksOffToACap(t *testing.T) {
	if got := lateRetryDelay(1); got != 200*time.Millisecond {
		t.Errorf("first delay %v, want 200ms", got)
	}
	if got := lateRetryDelay(3); got != 800*time.Millisecond {
		t.Errorf("third delay %v, want 800ms", got)
	}
	if got := lateRetryDelay(100); got != 30*time.Second {
		t.Errorf("delay after many attempts %v, want the 30s cap", got)
	}
}
