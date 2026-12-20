package bus_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/saeedafri/sms-be/internal/bus"
	"github.com/saeedafri/sms-be/internal/bus/bustest"
)

func TestLocalConformance(t *testing.T) {
	bustest.Run(t, func(t *testing.T) bustest.Harness {
		backend := bus.NewLocal(bus.LocalOptions{Partitions: 4})
		return bustest.Harness{Connect: func(*testing.T) bus.Bus { return backend.Connect() }}
	})
}

// A consumer that fell behind retention resumes at the oldest record kept, as
// a Kafka consumer with auto.offset.reset=earliest does, instead of stalling
// on an offset that no longer exists.
func TestLocalRetentionDropsTheOldestAndLaggardsResume(t *testing.T) {
	b := bus.NewLocal(bus.LocalOptions{Partitions: 1, Retention: 10})
	ctx := context.Background()
	for i := range 25 {
		err := b.Publish(ctx, bus.Record{Topic: bus.TopicWebhooksOut,
			Event: bus.Event{ID: fmt.Sprint(i), Key: []byte("k")}})
		if err != nil {
			t.Fatal(err)
		}
	}
	cctx, cancel := context.WithCancel(ctx)
	var got []bus.Event
	err := b.Consume(cctx, bus.ConsumeOptions{Group: "g", Topics: []bus.Topic{bus.TopicWebhooksOut}},
		func(_ context.Context, events []bus.Event) error {
			got = append(got, events...)
			if len(got) >= 10 {
				cancel()
			}
			return nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 10 || got[0].ID != "15" || got[0].Offset != 15 || got[9].ID != "24" {
		t.Fatalf("got %d records from %s (offset %d), want the newest 10 from 15", len(got), got[0].ID, got[0].Offset)
	}
}

func TestDedupForgetsOnlyPastItsWindow(t *testing.T) {
	d := bus.NewDedup(2)
	if !d.First("a") || !d.First("b") {
		t.Fatal("new ids reported as seen")
	}
	if d.First("a") {
		t.Fatal("a seen twice inside the window")
	}
	d.First("c") // pushes a out
	if !d.First("a") {
		t.Fatal("a still remembered past the window")
	}
}
