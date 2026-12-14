package connector

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A bind hands out its whole TPS and no more. One tick per message could not
// keep pace past a few thousand a second (a 10,000 TPS bind carried 4,811);
// handing out a millisecond's share per tick can, and a bind with takers
// always waiting must still never exceed its rate.
func TestABindHandsOutItsWholeTPSAndNoMore(t *testing.T) {
	// The pace that failed under load: no bind asks the runtime for a tick more
	// often than once a millisecond, whatever its TPS.
	for _, tps := range []int{1_000, 10_000, 100_000} {
		if tokenInterval(tps) < time.Millisecond {
			t.Errorf("a %d TPS bind ticks every %s", tps, tokenInterval(tps))
		}
	}
	for _, tps := range []int{50, 5_000, 20_000} {
		b := &SMPPBind{config: SMPPConfig{MaxTPS: tps}, ticker: time.NewTicker(tokenInterval(tps)),
			stop: make(chan struct{}), priorityTokens: make(chan struct{}), bulkTokens: make(chan struct{})}
		go b.issueTokens()

		var taken atomic.Int64
		var wg sync.WaitGroup
		deadline := time.Now().Add(time.Second)
		for range 64 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for time.Now().Before(deadline) {
					select {
					case <-b.bulkTokens:
						taken.Add(1)
					case <-time.After(10 * time.Millisecond):
					}
				}
			}()
		}
		wg.Wait()
		close(b.stop)
		b.ticker.Stop()

		got := int(taken.Load())
		if got > tps*105/100 {
			t.Errorf("%d TPS bind gave %d permissions in a second: over its rate", tps, got)
		}
		if got < tps*80/100 {
			t.Errorf("%d TPS bind gave only %d permissions in a second", tps, got)
		}
	}
}
