package auth

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeArgon replaces the argon2 call with one that records how many run at
// once and holds each for a moment, so the cap is visible without spending
// 64 MiB a call. Restored when the test ends.
func fakeArgon(t *testing.T, hold time.Duration) (peak *atomic.Int32, calls *atomic.Int32) {
	t.Helper()
	var running atomic.Int32
	peak, calls = &atomic.Int32{}, &atomic.Int32{}
	original := argonKey
	argonKey = func(password, salt []byte, time_, memory uint32, threads uint8, keyLen uint32) []byte {
		calls.Add(1)
		now := running.Add(1)
		for {
			seen := peak.Load()
			if now <= seen || peak.CompareAndSwap(seen, now) {
				break
			}
		}
		time.Sleep(hold)
		running.Add(-1)
		return make([]byte, keyLen)
	}
	t.Cleanup(func() { argonKey = original })
	return peak, calls
}

func TestHashesRunAtMostTheCapAtOnce(t *testing.T) {
	peak, calls := fakeArgon(t, 20*time.Millisecond)

	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if i%2 == 0 {
				_, _ = HashPasswordContext(context.Background(), "a-password")
			} else {
				_, _ = VerifyPasswordContext(context.Background(), DummyHash, "a-password")
			}
		}(i)
	}
	wg.Wait()

	if got := calls.Load(); got != 24 {
		t.Fatalf("argon2 ran %d times, want 24: every caller must still be served", got)
	}
	if got := peak.Load(); got > defaultConcurrentHashes {
		t.Fatalf("%d hashes ran at once, want at most %d", got, defaultConcurrentHashes)
	}
	if got := peak.Load(); got < 2 {
		t.Fatalf("peak concurrency %d: the cap should still let hashes run in parallel", got)
	}
}

func TestAWaitingCallerGivesUpWithItsContext(t *testing.T) {
	fakeArgon(t, 300*time.Millisecond)

	// Fill every slot.
	var wg sync.WaitGroup
	for i := 0; i < defaultConcurrentHashes; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = HashPasswordContext(context.Background(), "holder")
		}()
	}
	time.Sleep(30 * time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	started := time.Now()
	ok, err := VerifyPasswordContext(ctx, DummyHash, "x")
	if !errors.Is(err, context.DeadlineExceeded) || ok {
		t.Fatalf("VerifyPasswordContext = %v, %v; want false and the context's error", ok, err)
	}
	if waited := time.Since(started); waited > 200*time.Millisecond {
		t.Fatalf("waited %v: a cancelled caller must stop waiting for a slot", waited)
	}
	if _, err := HashPasswordContext(ctx, "x"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("HashPasswordContext error = %v, want the context's error", err)
	}
	wg.Wait()
}

// The unknown-email path verifies against DummyHash. It must still do the
// argon2 work, through the same slots, or timing tells registered addresses
// from unknown ones.
func TestDummyVerifyStillDoesTheWork(t *testing.T) {
	_, calls := fakeArgon(t, 0)
	if VerifyPassword(DummyHash, "whatever") {
		t.Fatal("DummyHash matched an arbitrary password")
	}
	if calls.Load() != 1 {
		t.Fatalf("argon2 ran %d times for the dummy verify, want 1", calls.Load())
	}
}

func TestSetMaxConcurrentHashes(t *testing.T) {
	t.Cleanup(func() { SetMaxConcurrentHashes(defaultConcurrentHashes) })
	peak, _ := fakeArgon(t, 15*time.Millisecond)
	SetMaxConcurrentHashes(1)

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = HashPasswordContext(context.Background(), "p")
		}()
	}
	wg.Wait()
	if peak.Load() != 1 {
		t.Fatalf("peak = %d with a cap of 1", peak.Load())
	}
	SetMaxConcurrentHashes(0) // ignored: never zero slots
	if _, err := HashPasswordContext(context.Background(), "p"); err != nil {
		t.Fatalf("a cap of 0 must be ignored, got %v", err)
	}
}
