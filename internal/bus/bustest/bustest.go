// Package bustest is the conformance suite for the bus port. Every adapter
// runs it, in-process ones directly and out-of-process ones through a thin
// client, and none is selectable in production until it passes
// (documentation/architecture-study/technology-comparison.md §9.6).
package bustest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/saeedafri/sms-be/internal/bus"
)

// Harness reaches one backend under test.
type Harness struct {
	// Connect returns a new client of the backend. Every call reaches the same
	// backend, as a second process would; the suite closes what it opens.
	Connect func(t *testing.T) bus.Bus
}

// wait bounds every consume in the suite. Generous: a Kafka group join
// takes seconds, and a slow CI box should not turn into a flaky test.
const wait = 30 * time.Second

const topic = bus.TopicSendsAccepted

// Run runs the suite. newHarness is called once per case, so cases share no
// state.
func Run(t *testing.T, newHarness func(t *testing.T) Harness) {
	cases := []struct {
		name string
		fn   func(t *testing.T, h Harness)
	}{
		{"RoundTripKeepsEveryField", roundTrip},
		{"OrderIsKeptPerKey", orderPerKey},
		{"AtLeastOnceWithAnIdempotentConsumer", atLeastOnce},
		{"RestartResumesFromTheCommittedOffset", restartResumes},
		{"UncommittedRecordsAreDeliveredAgain", uncommittedRedelivered},
		{"EveryGroupSeesEveryRecord", groupsIndependent},
		{"PoisonRecordGoesToTheDeadLetterTopic", deadLetter},
		{"RunningOutOfAttemptsStopsWithoutCommitting", attemptsExhausted},
		{"InvalidCallsAreRefused", invalid},
		{"ClosedBusRefusesToPublish", closed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.fn(t, newHarness(t))
		})
	}
}

func connect(t *testing.T, h Harness) bus.Bus {
	t.Helper()
	b := h.Connect(t)
	t.Cleanup(func() { _ = b.Close() })
	return b
}

func event(i int, key string) bus.Event {
	return bus.Event{ID: fmt.Sprintf("evt-%04d", i), Key: []byte(key), Type: "test.v1",
		Payload: []byte(fmt.Sprintf(`{"seq":%d}`, i)),
		Time:    time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC).Add(time.Duration(i) * time.Millisecond)}
}

func publish(t *testing.T, b bus.Bus, events ...bus.Event) {
	t.Helper()
	records := make([]bus.Record, len(events))
	for i, e := range events {
		records[i] = bus.Record{Topic: topic, Event: e}
	}
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	if err := b.Publish(ctx, records...); err != nil {
		t.Fatalf("publish: %v", err)
	}
}

// consumer runs Consume in the background until stop is called or until it
// returns on its own.
type consumer struct {
	cancel context.CancelFunc
	done   chan error
}

func consume(b bus.Bus, opts bus.ConsumeOptions, h bus.Handler) *consumer {
	ctx, cancel := context.WithCancel(context.Background())
	c := &consumer{cancel: cancel, done: make(chan error, 1)}
	go func() { c.done <- b.Consume(ctx, opts, h) }()
	return c
}

func (c *consumer) stop(t *testing.T) error {
	t.Helper()
	c.cancel()
	select {
	case err := <-c.done:
		return err
	case <-time.After(wait):
		t.Fatal("Consume did not return after its context ended")
		return nil
	}
}

// seen records what a handler was given.
type seen struct {
	mu     sync.Mutex
	counts map[string]int
	order  []bus.Event
	cond   chan struct{}
}

func newSeen() *seen { return &seen{counts: map[string]int{}, cond: make(chan struct{}, 1)} }

func (s *seen) add(events []bus.Event) {
	s.mu.Lock()
	for _, e := range events {
		s.counts[e.ID]++
		s.order = append(s.order, e)
	}
	s.mu.Unlock()
	select {
	case s.cond <- struct{}{}:
	default:
	}
}

func (s *seen) distinct() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.counts)
}

func (s *seen) has(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.counts[id] > 0
}

func (s *seen) waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.After(wait)
	for !ok() {
		select {
		case <-s.cond:
		case <-time.After(50 * time.Millisecond):
		case <-deadline:
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func roundTrip(t *testing.T, h Harness) {
	b := connect(t, h)
	want := event(7, "tenant-a")
	publish(t, b, want)

	got := newSeen()
	c := consume(b, bus.ConsumeOptions{Group: "g", Topics: []bus.Topic{topic}},
		func(_ context.Context, events []bus.Event) error { got.add(events); return nil })
	got.waitFor(t, "the record", func() bool { return got.distinct() == 1 })
	if err := c.stop(t); err != nil {
		t.Fatalf("Consume returned %v after its context ended, want nil", err)
	}
	e := got.order[0]
	if e.ID != want.ID || string(e.Key) != string(want.Key) || e.Type != want.Type ||
		string(e.Payload) != string(want.Payload) || !e.Time.Equal(want.Time.Truncate(time.Millisecond)) {
		t.Errorf("got %+v, want %+v", e, want)
	}
	if e.Topic != topic || e.Offset < 0 || e.Partition < 0 {
		t.Errorf("consumed event names topic %q partition %d offset %d", e.Topic, e.Partition, e.Offset)
	}
}

func orderPerKey(t *testing.T, h Harness) {
	b := connect(t, h)
	const keys, perKey = 4, 250
	// Interleaved across keys and spread over many Publish calls, so order
	// has to survive batching on the way in.
	var all []bus.Event
	for i := range keys * perKey {
		all = append(all, event(i, fmt.Sprintf("tenant-%d", i%keys)))
	}
	for chunk := range slices.Chunk(all, 37) {
		publish(t, b, chunk...)
	}

	got := newSeen()
	c := consume(b, bus.ConsumeOptions{Group: "g", Topics: []bus.Topic{topic}, MaxBatch: 64},
		func(_ context.Context, events []bus.Event) error { got.add(events); return nil })
	got.waitFor(t, "every record", func() bool { return got.distinct() == keys*perKey })
	_ = c.stop(t)

	// At least once allows a record to come again; order means that when a
	// record is first seen, every earlier record of its key already was.
	last := map[string]int{}
	first := map[string]bool{}
	for _, e := range got.order {
		if first[e.ID] {
			continue
		}
		first[e.ID] = true
		var seq int
		fmt.Sscanf(e.ID, "evt-%d", &seq)
		k := string(e.Key)
		if _, ok := last[k]; !ok && seq >= keys {
			t.Fatalf("key %s: first record seen is %s, not the key's first", k, e.ID)
		}
		if prev, ok := last[k]; ok && seq != prev+keys {
			t.Fatalf("key %s: %s first seen after seq %d; order per key broken", k, e.ID, prev)
		}
		last[k] = seq
	}
}

func atLeastOnce(t *testing.T, h Harness) {
	b := connect(t, h)
	const n = 300
	var events []bus.Event
	for i := range n {
		events = append(events, event(i, fmt.Sprintf("tenant-%d", i%3)))
	}
	publish(t, b, events...)

	// The effect is applied once per id however often a record arrives.
	dedup := bus.NewDedup(10_000)
	var mu sync.Mutex
	applied := map[string]int{}
	failed := false
	deliveries := newSeen()
	c := consume(b, bus.ConsumeOptions{Group: "g", Topics: []bus.Topic{topic},
		MaxBatch: 50, RetryBackoff: time.Millisecond},
		func(_ context.Context, batch []bus.Event) error {
			deliveries.add(batch)
			mu.Lock()
			defer mu.Unlock()
			// The first batch holding evt-0137 fails after applying part of
			// itself, the way a sink write fails halfway.
			for i, e := range batch {
				if e.ID == "evt-0137" && !failed {
					failed = true
					for _, done := range batch[:i] {
						if dedup.First(done.ID) {
							applied[done.ID]++
						}
					}
					return errors.New("sink unavailable")
				}
			}
			for _, e := range batch {
				if dedup.First(e.ID) {
					applied[e.ID]++
				}
			}
			return nil
		})
	deliveries.waitFor(t, "every record", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(applied) == n
	})
	_ = c.stop(t)

	mu.Lock()
	defer mu.Unlock()
	for id, count := range applied {
		if count != 1 {
			t.Errorf("%s applied %d times, want once", id, count)
		}
	}
	deliveries.mu.Lock()
	defer deliveries.mu.Unlock()
	if deliveries.counts["evt-0137"] < 2 {
		t.Errorf("evt-0137 delivered %d times; a failed batch must be delivered again", deliveries.counts["evt-0137"])
	}
}

func restartResumes(t *testing.T, h Harness) {
	b := connect(t, h)
	var first []bus.Event
	for i := range 100 {
		first = append(first, event(i, fmt.Sprintf("tenant-%d", i%5)))
	}
	publish(t, b, first...)

	handledA := newSeen()
	a := consume(b, bus.ConsumeOptions{Group: "g", Topics: []bus.Topic{topic}, MaxBatch: 10},
		func(_ context.Context, events []bus.Event) error { handledA.add(events); return nil })
	handledA.waitFor(t, "the first hundred", func() bool { return handledA.distinct() == 100 })
	if err := a.stop(t); err != nil {
		t.Fatalf("first consumer stopped with %v", err)
	}

	var second []bus.Event
	for i := 100; i < 200; i++ {
		second = append(second, event(i, fmt.Sprintf("tenant-%d", i%5)))
	}
	publish(t, b, second...)

	// A new client, as the restarted process would have.
	b2 := connect(t, h)
	handledB := newSeen()
	c := consume(b2, bus.ConsumeOptions{Group: "g", Topics: []bus.Topic{topic}},
		func(_ context.Context, events []bus.Event) error { handledB.add(events); return nil })
	handledB.waitFor(t, "the second hundred", func() bool {
		for _, e := range second {
			if !handledB.has(e.ID) {
				return false
			}
		}
		return true
	})
	_ = c.stop(t)
	for _, e := range first {
		if handledB.has(e.ID) {
			t.Fatalf("%s was handled and committed before the restart and delivered again after it", e.ID)
		}
	}
}

func uncommittedRedelivered(t *testing.T, h Harness) {
	b := connect(t, h)
	var events []bus.Event
	for i := range 50 {
		events = append(events, event(i, "tenant-a"))
	}
	publish(t, b, events...)

	// The first consumer is told about records and dies before handling
	// them: its handler fails and its context ends, as a crash would.
	gotA := newSeen()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- b.Consume(ctx, bus.ConsumeOptions{Group: "g", Topics: []bus.Topic{topic}},
			func(_ context.Context, batch []bus.Event) error {
				gotA.add(batch)
				cancel()
				return errors.New("crashed")
			})
	}()
	select {
	case <-done:
	case <-time.After(wait):
		t.Fatal("first consumer did not stop")
	}
	if gotA.distinct() == 0 {
		t.Fatal("first consumer was handed nothing")
	}

	b2 := connect(t, h)
	gotB := newSeen()
	c := consume(b2, bus.ConsumeOptions{Group: "g", Topics: []bus.Topic{topic}},
		func(_ context.Context, batch []bus.Event) error { gotB.add(batch); return nil })
	gotB.waitFor(t, "every record again", func() bool { return gotB.distinct() == len(events) })
	_ = c.stop(t)
}

func groupsIndependent(t *testing.T, h Harness) {
	b := connect(t, h)
	var events []bus.Event
	for i := range 40 {
		events = append(events, event(i, fmt.Sprintf("k%d", i%4)))
	}
	publish(t, b, events...)
	for _, group := range []string{"settlement", "warehouse"} {
		got := newSeen()
		c := consume(b, bus.ConsumeOptions{Group: group, Topics: []bus.Topic{topic}},
			func(_ context.Context, batch []bus.Event) error { got.add(batch); return nil })
		got.waitFor(t, group+" to see every record", func() bool { return got.distinct() == len(events) })
		_ = c.stop(t)
	}
}

func deadLetter(t *testing.T, h Harness) {
	b := connect(t, h)
	var events []bus.Event
	for i := range 10 {
		events = append(events, event(i, "tenant-a"))
	}
	events[4].ID = "poison"
	publish(t, b, events...)

	handled := newSeen()
	c := consume(b, bus.ConsumeOptions{Group: "g", Topics: []bus.Topic{topic},
		MaxAttempts: 2, DeadLetter: true, RetryBackoff: time.Millisecond},
		func(_ context.Context, batch []bus.Event) error {
			for _, e := range batch {
				if e.ID == "poison" {
					return errors.New("cannot parse")
				}
			}
			handled.add(batch)
			return nil
		})
	handled.waitFor(t, "the good records around the poison one", func() bool { return handled.distinct() == 9 })
	if err := c.stop(t); err != nil {
		t.Fatalf("Consume stopped with %v", err)
	}
	if handled.has("poison") {
		t.Fatal("the poison record was reported handled")
	}

	parked := newSeen()
	d := consume(b, bus.ConsumeOptions{Group: "dlq-reader", Topics: []bus.Topic{bus.DeadLetter(topic)}},
		func(_ context.Context, batch []bus.Event) error { parked.add(batch); return nil })
	parked.waitFor(t, "the poison record on the dead-letter topic", func() bool { return parked.has("poison") })
	_ = d.stop(t)
	if p := parked.order[0]; string(p.Payload) != string(events[4].Payload) || string(p.Key) != "tenant-a" {
		t.Errorf("parked record lost its payload or key: %+v", p)
	}
}

func attemptsExhausted(t *testing.T, h Harness) {
	b := connect(t, h)
	publish(t, b, event(1, "tenant-a"))
	attempts := 0
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	err := b.Consume(ctx, bus.ConsumeOptions{Group: "g", Topics: []bus.Topic{topic},
		MaxAttempts: 3, RetryBackoff: time.Millisecond},
		func(context.Context, []bus.Event) error { attempts++; return errors.New("always") })
	if !errors.Is(err, bus.ErrAttemptsExhausted) {
		t.Fatalf("Consume returned %v, want ErrAttemptsExhausted", err)
	}
	if attempts != 3 {
		t.Errorf("handler tried %d times, want 3", attempts)
	}
	// Nothing was committed: the record is still there for the next run.
	b2 := connect(t, h)
	got := newSeen()
	c := consume(b2, bus.ConsumeOptions{Group: "g", Topics: []bus.Topic{topic}},
		func(_ context.Context, batch []bus.Event) error { got.add(batch); return nil })
	got.waitFor(t, "the failed record again", func() bool { return got.distinct() == 1 })
	_ = c.stop(t)
}

func invalid(t *testing.T, h Harness) {
	b := connect(t, h)
	ctx := context.Background()
	if err := b.Publish(ctx, bus.Record{Topic: topic, Event: bus.Event{Key: []byte("k")}}); !errors.Is(err, bus.ErrInvalid) {
		t.Errorf("publish without an id: %v, want ErrInvalid", err)
	}
	if err := b.Publish(ctx, bus.Record{Event: bus.Event{ID: "x"}}); !errors.Is(err, bus.ErrInvalid) {
		t.Errorf("publish without a topic: %v, want ErrInvalid", err)
	}
	noop := func(context.Context, []bus.Event) error { return nil }
	if err := b.Consume(ctx, bus.ConsumeOptions{Topics: []bus.Topic{topic}}, noop); !errors.Is(err, bus.ErrInvalid) {
		t.Errorf("consume without a group: %v, want ErrInvalid", err)
	}
	if err := b.Consume(ctx, bus.ConsumeOptions{Group: "g", Topics: []bus.Topic{topic}, DeadLetter: true}, noop); !errors.Is(err, bus.ErrInvalid) {
		t.Errorf("dead-lettering without MaxAttempts: %v, want ErrInvalid", err)
	}
}

func closed(t *testing.T, h Harness) {
	b := h.Connect(t)
	if err := b.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	err := b.Publish(context.Background(), bus.Record{Topic: topic, Event: event(1, "k")})
	if !errors.Is(err, bus.ErrClosed) {
		t.Errorf("publish after close: %v, want ErrClosed", err)
	}
}
