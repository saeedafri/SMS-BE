package bus_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/saeedafri/sms-be/internal/bus"
)

func TestShadowPublishesWhatItIsOffered(t *testing.T) {
	b := bus.NewLocal(bus.LocalOptions{})
	s := bus.NewShadow(b, 1000, nil)
	for i := range 700 {
		if !s.Offer(bus.Record{Topic: bus.TopicMessagesSettled,
			Event: bus.Event{ID: fmt.Sprint(i), Key: []byte("tenant")}}) {
			t.Fatalf("record %d dropped with room in the buffer", i)
		}
	}
	s.Close(5 * time.Second)
	if got := s.Published.Load(); got != 700 {
		t.Fatalf("published %d, want 700", got)
	}
	if s.Offer(bus.Record{Topic: bus.TopicMessagesSettled, Event: bus.Event{ID: "late"}}) {
		t.Fatal("offer accepted after close")
	}
}

// blockedBus never answers, as a Kafka cluster that is down does until the
// delivery timeout.
type blockedBus struct{ bus.Bus }

func (blockedBus) Publish(ctx context.Context, _ ...bus.Record) error {
	<-ctx.Done()
	return ctx.Err()
}

// The whole point of a shadow: the traffic it copies never waits for it.
func TestShadowNeverBlocksTheCallerWhenTheBusIsDown(t *testing.T) {
	s := bus.NewShadow(blockedBus{}, 10, nil)
	defer s.Close(0)
	start := time.Now()
	dropped := 0
	for i := range 10_000 {
		if !s.Offer(bus.Record{Topic: bus.TopicMessagesSettled, Event: bus.Event{ID: fmt.Sprint(i)}}) {
			dropped++
		}
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("10,000 offers took %s against a stuck bus", elapsed)
	}
	if dropped == 0 || s.Dropped.Load() != int64(dropped) {
		t.Fatalf("dropped %d, counter says %d", dropped, s.Dropped.Load())
	}
}

type failingBus struct{ bus.Bus }

func (failingBus) Publish(context.Context, ...bus.Record) error { return errors.New("broker down") }

func TestShadowCountsFailedPublishes(t *testing.T) {
	s := bus.NewShadow(failingBus{}, 100, nil)
	for i := range 30 {
		s.Offer(bus.Record{Topic: bus.TopicMessagesSettled, Event: bus.Event{ID: fmt.Sprint(i)}})
	}
	s.Close(5 * time.Second)
	if s.Failed.Load() != 30 || s.Published.Load() != 0 {
		t.Fatalf("failed %d published %d, want 30 and 0", s.Failed.Load(), s.Published.Load())
	}
}

func TestNilShadowDropsQuietly(t *testing.T) {
	var s *bus.Shadow
	if s.Offer(bus.Record{}) {
		t.Fatal("nil shadow accepted a record")
	}
	s.Close(time.Second)
}
