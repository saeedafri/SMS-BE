package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kfake"

	"github.com/saeedafri/sms-be/internal/bus"
	"github.com/saeedafri/sms-be/internal/platform/config"
	"github.com/saeedafri/sms-be/internal/store"
)

func quiet() *slog.Logger { return slog.New(slog.DiscardHandler) }

// The defaults open nothing and install no hook: the single node runs as it
// always has.
func TestMultinodeDefaultsChangeNothing(t *testing.T) {
	shadow, stop, err := startMultinode(context.Background(),
		config.Multinode{BusDriver: "local", NodeRole: "all", NodeID: "n1"}, quiet())
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if shadow != nil || shadowSettled(shadow) != nil {
		t.Fatal("a shadow hook exists with shadow publish off")
	}
}

func TestSettledRecordCarriesNoPersonalData(t *testing.T) {
	tenant, id, campaign := uuid.New(), uuid.New(), uuid.New()
	code := "DELIVRD_FAIL"
	delivered := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	r, err := settledRecord(store.Identity{TenantID: tenant}, store.MessageRecord{
		ID: id, CampaignID: &campaign, Channel: "SMS", Country: "IN", Msisdn: "+919812345678",
		Status: "undelivered", ErrorCode: &code, Segments: 2, CostMinor: 0, Currency: "INR",
		Carrier: "AIRTEL", DeliveredAt: &delivered, UpdatedAt: delivered})
	if err != nil {
		t.Fatal(err)
	}
	if r.Topic != bus.TopicMessagesSettled || r.Event.ID != id.String()+":undelivered" ||
		string(r.Event.Key) != tenant.String() || r.Event.Type != "message.settled.v1" {
		t.Fatalf("record %+v", r)
	}
	if strings.Contains(string(r.Event.Payload), "9812345678") {
		t.Fatalf("payload carries the recipient: %s", r.Event.Payload)
	}
	var e settledEventV1
	if err := json.Unmarshal(r.Event.Payload, &e); err != nil {
		t.Fatal(err)
	}
	if e.CampaignID != campaign.String() || e.ErrorCode != code || e.Segments != 2 || e.Carrier != "AIRTEL" {
		t.Errorf("payload %+v", e)
	}
}

// End to end against an in-memory cluster: with BUS_DRIVER=kafka and the
// shadow on, a settled message offered through the server hook lands on the
// settled topic, once, under its idempotency id.
func TestShadowPublishReachesKafka(t *testing.T) {
	cluster, err := kfake.NewCluster(kfake.NumBrokers(3))
	if err != nil {
		t.Fatal(err)
	}
	defer cluster.Close()
	cfg := config.Multinode{BusDriver: "kafka", NodeRole: "all", NodeID: "node-1",
		ShadowPublish: true, ShadowBuffer: 100,
		Kafka: config.Kafka{Brokers: cluster.ListenAddrs(), ClientID: "relay-node-1", TopicPrefix: "relay.",
			Partitions: 3, ReplicationFactor: 3, MinInsyncReplicas: 2, CreateTopics: true}}
	shadow, stop, err := startMultinode(context.Background(), cfg, quiet())
	if err != nil {
		t.Fatal(err)
	}
	hook := shadowSettled(shadow)
	if hook == nil {
		t.Fatal("no hook with shadow publish on")
	}
	tenant, id := uuid.New(), uuid.New()
	hook(store.Identity{TenantID: tenant}, store.MessageRecord{ID: id, Status: "delivered",
		Channel: "SMS", Currency: "INR", UpdatedAt: time.Now()})
	stop() // flushes the shadow

	reader, err := bus.NewKafka(bus.KafkaOptions{Brokers: cluster.ListenAddrs(), TopicPrefix: "relay."})
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var got []bus.Event
	_ = reader.Consume(ctx, bus.ConsumeOptions{Group: "verify", Topics: []bus.Topic{bus.TopicMessagesSettled}},
		func(_ context.Context, events []bus.Event) error {
			got = append(got, events...)
			cancel()
			return nil
		})
	if len(got) != 1 || got[0].ID != id.String()+":delivered" || string(got[0].Key) != tenant.String() {
		t.Fatalf("settled topic holds %+v", got)
	}
}

// Wrong security settings with Kafka chosen stop the process.
func TestMultinodeUnreadableCertificateStopsBoot(t *testing.T) {
	cfg := config.Multinode{BusDriver: "kafka", NodeRole: "all", NodeID: "n1",
		Kafka: config.Kafka{Brokers: []string{"127.0.0.1:1"}, TLS: true, TLSCAFile: "/nonexistent/ca.pem"}}
	if _, _, err := startMultinode(context.Background(), cfg, quiet()); err == nil {
		t.Fatal("booted with an unreadable CA file")
	}
}
