package connector

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestTheInFlightBoundIsTPSTimesTheRoundTrip(t *testing.T) {
	for name, tc := range map[string]struct {
		rate    RCSRate
		latency time.Duration
		want    int
	}{
		"airtel default":   {RCSRate{TPS: 40}, 150 * time.Millisecond, 9},
		"airtel raised":    {RCSRate{TPS: 300}, 200 * time.Millisecond, 90},
		"jio raised":       {RCSRate{TPS: 1000}, 200 * time.Millisecond, 300},
		"vi with burst":    {RCSRate{TPS: 100, BurstPercent: 20}, 100 * time.Millisecond, 18},
		"fast carrier":     {RCSRate{TPS: 10}, 5 * time.Millisecond, rcsMinInFlight},
		"enormous":         {RCSRate{TPS: 100_000}, time.Second, rcsMaxInFlight},
		"unpaced as today": {RCSRate{}, time.Second, rcsUnpacedInFlight},
	} {
		if got := inFlightFor(tc.rate, tc.latency); got != tc.want {
			t.Errorf("%s: %d, want %d", name, got, tc.want)
		}
	}
}

func TestSlotsServePriorityFirstAndNeverLeakOnCancel(t *testing.T) {
	s := newSlots(1)
	if err := s.acquire(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	order := make(chan string, 2)
	go func() { _ = s.acquire(context.Background(), false); order <- "bulk"; s.release() }()
	time.Sleep(10 * time.Millisecond)
	go func() { _ = s.acquire(context.Background(), true); order <- "otp"; s.release() }()
	time.Sleep(10 * time.Millisecond)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := s.acquire(cancelled, false); err == nil {
		t.Fatal("a cancelled wait got a slot")
	}
	s.release()
	if first, second := <-order, <-order; first != "otp" || second != "bulk" {
		t.Errorf("served %s then %s, want the OTP first", first, second)
	}
	if limit, inFlight := s.snapshot(); inFlight != 0 || limit != 1 {
		t.Errorf("after everyone left: %d in flight of %d, want 0 (no slot leaked)", inFlight, limit)
	}
	s.setLimit(3)
	for range 3 {
		if err := s.acquire(cancelled, false); err != nil {
			t.Fatalf("a raised limit did not admit: %v", err)
		}
	}
}

// slowSender holds each request for a while and records the most it ever had
// on the wire at once.
type slowSender struct {
	recordingGateway
	hold    time.Duration
	now     atomic.Int32
	highest atomic.Int32
}

func (g *slowSender) SendOne(_ context.Context, s Submission) Receipt {
	n := g.now.Add(1)
	for {
		top := g.highest.Load()
		if n <= top || g.highest.CompareAndSwap(top, n) {
			break
		}
	}
	time.Sleep(g.hold)
	g.now.Add(-1)
	return Receipt{MessageID: s.MessageID, Accepted: true}
}

func batchOf(n int, prefix string) []Submission {
	out := make([]Submission, n)
	for i := range out {
		out[i] = Submission{MessageID: fmt.Sprintf("%s-%d", prefix, i), Carrier: "JIO"}
	}
	return out
}

// One campaign is no longer stuck at 8 requests in flight (~107 msg/s at
// 150 ms): it can use everything the account allows.
func TestOneCampaignCanUseTheWholeAccount(t *testing.T) {
	gateway := &slowSender{recordingGateway: recordingGateway{name: "jio"}, hold: 30 * time.Millisecond}
	router := &RCSRouter{}
	router.Sync([]RCSAccount{{ID: "acct", Carrier: "JIO", Version: "1",
		Build: func() (RCSGateway, error) { return gateway, nil }}})
	if _, err := router.Submit(context.Background(), batchOf(64, "c")); err != nil {
		t.Fatal(err)
	}
	if got := gateway.highest.Load(); got <= 8 {
		t.Errorf("at most %d in flight, want well past the old 8 workers", got)
	}
}

// Many campaigns together cannot put more on the wire than the account's
// bound: the bound is the account's, not each caller's.
func TestManyCampaignsShareOneAccountsBound(t *testing.T) {
	gateway := &slowSender{recordingGateway: recordingGateway{name: "jio"}, hold: 20 * time.Millisecond}
	router := &RCSRouter{NewLimiter: func(string, RCSRate) RateLimiter { return nil }}
	// 20 TPS at 150 ms is a bound of 5; the measured 20 ms takes it to the floor of 4.
	router.Sync([]RCSAccount{{ID: "acct", Carrier: "JIO", Version: "1", Rate: RCSRate{TPS: 20},
		Build: func() (RCSGateway, error) { return gateway, nil }}})
	var wg sync.WaitGroup
	for c := range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := router.Submit(context.Background(), batchOf(20, fmt.Sprint(c))); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got := gateway.highest.Load(); got > 5 {
		t.Errorf("%d in flight at once across campaigns, want at most the account's 5", got)
	}
	if bounds := router.InFlight()["acct"]; bounds[0] != rcsMinInFlight || bounds[1] != 0 {
		t.Errorf("bound and use after = %v, want the floor and nothing in flight", bounds)
	}
}
