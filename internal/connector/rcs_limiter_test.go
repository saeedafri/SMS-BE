package connector

import (
	"context"
	"sort"
	"sync"
	"testing"
	"time"
)

// grants reserves n requests at one instant on a bucket that has been idle
// (full) and returns when each may leave, sorted.
func grants(rate RCSRate, n int) []time.Duration {
	start := time.Unix(1_700_000_000, 0)
	bucket := newTokenBucket(rate, func() time.Time { return start })
	out := make([]time.Duration, n)
	for i := range out {
		out[i] = bucket.reserve()
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// mostInWindow is the largest number of grants in any window of length w.
func mostInWindow(at []time.Duration, w time.Duration) int {
	most, first := 0, 0
	for last := range at {
		for at[last]-at[first] >= w {
			first++
		}
		most = max(most, last-first+1)
	}
	return most
}

// The carriers' rules are per window, not on average: Airtel's 40 TPS must
// hold in every second, Vi's +20% may only be spent while every 30 s window
// stays within TPS x 30 (ViRBM APIs v9 PDF pp.64-66). A full bucket at the
// start is the worst case: an idle account suddenly handed a campaign.
func TestTheRCSBucketKeepsEveryWindowWithinTheContract(t *testing.T) {
	airtel := grants(RCSRate{TPS: 40}, 400)
	if most := mostInWindow(airtel, time.Second); most > 40 {
		t.Errorf("airtel: %d requests in one second, want at most 40", most)
	}
	if last := airtel[len(airtel)-1]; last > 11*time.Second {
		t.Errorf("airtel: 400 requests took %v, want about 10 s (the bucket is not too slow)", last)
	}

	vi := grants(RCSRate{TPS: 100, BurstPercent: 20, BurstWindow: 30 * time.Second}, 9000)
	if most := mostInWindow(vi, time.Second); most > 120 {
		t.Errorf("vi: %d requests in one second, want at most 120 (+20%%)", most)
	}
	if most := mostInWindow(vi, 30*time.Second); most > 3000 {
		t.Errorf("vi: %d requests in 30 s, want at most 3,000 (TPS x 30)", most)
	}
	if most := mostInWindow(vi, time.Second); most <= 100 {
		t.Errorf("vi: %d requests in the best second, want the burst actually used", most)
	}
}

func TestAWaitThatIsCancelledGivesItsTokenBack(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	bucket := newTokenBucket(RCSRate{TPS: 2}, func() time.Time { return now })
	bucket.reserve() // the one token
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := bucket.Wait(ctx); err == nil {
		t.Fatal("a cancelled wait returned no error")
	}
	if wait := bucket.reserve(); wait > time.Second {
		t.Errorf("next wait %v: the cancelled reservation was kept", wait)
	}
}

func TestTheDocumentedDefaultsPaceAirtelAndJioOnly(t *testing.T) {
	if DefaultRCSRate("airtel").TPS != 40 || DefaultRCSRate("jio").TPS != 200 {
		t.Errorf("airtel %v jio %v, want 40 and 200", DefaultRCSRate("airtel"), DefaultRCSRate("jio"))
	}
	for _, vendor := range []string{"vi", "google", "trustsignal"} {
		if DefaultRCSRate(vendor).TPS != 0 || NewLocalRateLimiter(DefaultRCSRate(vendor)) != nil {
			t.Errorf("%s has a default rate, want unpaced: it publishes none", vendor)
		}
	}
}

// The router sends no faster than the account's contract, whoever is
// sending: two campaigns' batches together still keep to it.
func TestTheRouterSendsAtTheAccountsContractedRate(t *testing.T) {
	gateway := &scriptedSender{recordingGateway: recordingGateway{name: "jio"}}
	router := &RCSRouter{}
	router.Sync([]RCSAccount{{ID: "acct-1", Carrier: "JIO", Version: "1", Rate: RCSRate{TPS: 100},
		Build: func() (RCSGateway, error) { return gateway, nil }}})
	start := time.Now()
	var wg sync.WaitGroup
	for c := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			batch := make([]Submission, 30)
			for i := range batch {
				batch[i] = Submission{MessageID: string(rune('a'+c)) + string(rune('A'+i)), Carrier: "JIO"}
			}
			if _, err := router.Submit(context.Background(), batch); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	// 60 requests at 100/s from a full bucket of 1: at least 59 x 1/99 s.
	if elapsed := time.Since(start); elapsed < 550*time.Millisecond {
		t.Errorf("60 sends took %v, want at least ~0.6 s at 100/s", elapsed)
	}
	if got := router.Rates()["acct-1"]; got.TPS != 100 {
		t.Errorf("rates = %v, want acct-1 at 100", router.Rates())
	}
}

// The seam for a shared (multi-node) limiter: the router asks NewLimiter, by
// account id, and uses what it gets.
func TestASharedLimiterCanReplaceTheLocalOne(t *testing.T) {
	var asked []string
	var used int
	var mu sync.Mutex
	router := &RCSRouter{NewLimiter: func(key string, rate RCSRate) RateLimiter {
		asked = append(asked, key)
		return limiterFunc(func(context.Context) error { mu.Lock(); used++; mu.Unlock(); return nil })
	}}
	gateway := &scriptedSender{recordingGateway: recordingGateway{name: "jio"}}
	router.Sync([]RCSAccount{{ID: "acct-9", Carrier: "JIO", Version: "1", Rate: RCSRate{TPS: 5},
		Build: func() (RCSGateway, error) { return gateway, nil }}})
	if _, err := router.Submit(context.Background(), []Submission{{MessageID: "m", Carrier: "JIO"}}); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || asked[0] != "acct-9" || used != 1 {
		t.Errorf("asked %v, used %d; want the account's id asked once and its limiter used", asked, used)
	}
}

type limiterFunc func(context.Context) error

func (f limiterFunc) Wait(ctx context.Context) error { return f(ctx) }
