package bus_test

import (
	"context"

	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kfake"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"

	"github.com/saeedafri/sms-be/internal/bus"
	"github.com/saeedafri/sms-be/internal/bus/bustest"
)

const prefix = "relay."

// newCluster is an in-memory Kafka cluster of three brokers with Relay's
// topics created as the bootstrap script creates them: RF 3,
// min.insync.replicas 2. Nothing is started outside the test process.
func newCluster(t *testing.T, opts ...kfake.Opt) *kfake.Cluster {
	t.Helper()
	cluster, err := kfake.NewCluster(append([]kfake.Opt{kfake.NumBrokers(3)}, opts...)...)
	if err != nil {
		t.Fatalf("kfake: %v", err)
	}
	t.Cleanup(cluster.Close)
	admin := newKafka(t, cluster, "")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := admin.EnsureTopics(ctx, bus.TopicSettings{Partitions: 6, ReplicationFactor: 3, MinInsyncReplicas: 2}); err != nil {
		t.Fatalf("ensure topics: %v", err)
	}
	return cluster
}

func newKafka(t *testing.T, cluster *kfake.Cluster, transactionalID string) *bus.Kafka {
	t.Helper()
	k, err := bus.NewKafka(bus.KafkaOptions{Brokers: cluster.ListenAddrs(), ClientID: "relay-test",
		TopicPrefix: prefix, TransactionalID: transactionalID, DeliveryTimeout: 20 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = k.Close() })
	return k
}

func TestKafkaConformance(t *testing.T) {
	bustest.Run(t, func(t *testing.T) bustest.Harness {
		cluster := newCluster(t)
		return bustest.Harness{Connect: func(t *testing.T) bus.Bus { return newKafka(t, cluster, "") }}
	})
}

// The same suite with every Publish as a transaction, the mode a node uses
// when one hand-off must put records on two topics together.
func TestKafkaTransactionalConformance(t *testing.T) {
	bustest.Run(t, func(t *testing.T) bustest.Harness {
		cluster := newCluster(t)
		n := 0
		return bustest.Harness{Connect: func(t *testing.T) bus.Bus {
			n++
			return newKafka(t, cluster, fmt.Sprintf("relay-node-%d", n))
		}}
	})
}

// rawCount reads a topic from the start with a plain client and counts the
// records actually stored, duplicates included, which is what a consumer
// deduplicating by id would hide.
func rawCount(t *testing.T, cluster *kfake.Cluster, topic string, readCommitted bool) int {
	t.Helper()
	opts := []kgo.Opt{kgo.SeedBrokers(cluster.ListenAddrs()...), kgo.ConsumeTopics(topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart())}
	if readCommitted {
		opts = append(opts, kgo.FetchIsolationLevel(kgo.ReadCommitted()))
	}
	cl, err := kgo.NewClient(opts...)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	count := 0
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		fetches := cl.PollFetches(ctx)
		cancel()
		if fetches.NumRecords() == 0 {
			return count
		}
		count += fetches.NumRecords()
	}
}

// A produce the broker applied and whose answer was lost — a timeout after the
// append — is retried by the client. The idempotent producer's sequence numbers
// make the broker drop the second copy, so the log holds each record once.
func TestKafkaProducerRetriesDoNotDuplicate(t *testing.T) {
	cluster := newCluster(t)
	var faulted atomic.Int32
	cluster.Fault(kfake.Fault{
		Keys:  []kmsg.Key{kmsg.Produce},
		Topic: prefix + string(bus.TopicReceiptsRaw),
		// REQUEST_TIMED_OUT is answered after the records are appended.
		Err:   kerr.RequestTimedOut,
		Count: 3,
		When:  func(kmsg.Request) bool { faulted.Add(1); return true },
	})
	k := newKafka(t, cluster, "")
	const n = 200
	records := make([]bus.Record, n)
	for i := range records {
		records[i] = bus.Record{Topic: bus.TopicReceiptsRaw, Event: bus.Event{
			ID: fmt.Sprintf("airtel:%d", i), Key: []byte(fmt.Sprintf("airtel:%d", i%7)), Payload: []byte("dlr")}}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := k.Publish(ctx, records...); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if faulted.Load() == 0 {
		t.Fatal("no produce was faulted; the test proved nothing")
	}
	if got := rawCount(t, cluster, prefix+string(bus.TopicReceiptsRaw), false); got != n {
		t.Fatalf("topic holds %d records after retried produces, want exactly %d", got, n)
	}
}

// A transactional Publish that fails part-way is aborted: consumers reading
// committed records see none of it, not the half that made it.
func TestKafkaFailedTransactionIsInvisible(t *testing.T) {
	cluster := newCluster(t)
	cluster.Fault(kfake.Fault{Keys: []kmsg.Key{kmsg.Produce},
		Topic: prefix + string(bus.TopicMessagesSettled), Err: kerr.TopicAuthorizationFailed, Count: -1})
	k := newKafka(t, cluster, "relay-node-a")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err := k.Publish(ctx,
		bus.Record{Topic: bus.TopicSendsAccepted, Event: bus.Event{ID: "m1", Key: []byte("t")}},
		bus.Record{Topic: bus.TopicMessagesSettled, Event: bus.Event{ID: "m1:delivered", Key: []byte("t")}})
	if err == nil {
		t.Fatal("publish succeeded with one topic refusing every write")
	}
	if got := rawCount(t, cluster, prefix+string(bus.TopicSendsAccepted), true); got != 0 {
		t.Fatalf("read_committed consumer sees %d records of an aborted transaction", got)
	}
	// And the producer is usable afterwards.
	if err := k.Publish(ctx, bus.Record{Topic: bus.TopicSendsAccepted,
		Event: bus.Event{ID: "m2", Key: []byte("t")}}); err != nil {
		t.Fatalf("publish after an aborted transaction: %v", err)
	}
	if got := rawCount(t, cluster, prefix+string(bus.TopicSendsAccepted), true); got != 1 {
		t.Fatalf("committed records = %d, want 1", got)
	}
}

// A commit the coordinator applied and answered as failed must not make the
// consumer stop or skip: it carries on, and what it handled stays handled.
func TestKafkaCommitFailureIsNotFatal(t *testing.T) {
	cluster := newCluster(t)
	cluster.Fault(kfake.Fault{Keys: []kmsg.Key{kmsg.OffsetCommit}, Err: kerr.CoordinatorNotAvailable})
	k := newKafka(t, cluster, "")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for i := range 20 {
		if err := k.Publish(ctx, bus.Record{Topic: bus.TopicWebhooksOut,
			Event: bus.Event{ID: fmt.Sprint(i), Key: []byte("endpoint-1")}}); err != nil {
			t.Fatal(err)
		}
	}
	seen := map[string]bool{}
	cctx, stop := context.WithCancel(ctx)
	err := k.Consume(cctx, bus.ConsumeOptions{Group: "webhooks", Topics: []bus.Topic{bus.TopicWebhooksOut}, MaxBatch: 5},
		func(_ context.Context, events []bus.Event) error {
			for _, e := range events {
				seen[e.ID] = true
			}
			if len(seen) == 20 {
				stop()
			}
			return nil
		})
	if err != nil {
		t.Fatalf("Consume returned %v", err)
	}
	if len(seen) != 20 {
		t.Fatalf("handled %d of 20", len(seen))
	}
}

func TestKafkaMissingTopicsNamesWhatTheScriptHasNotCreated(t *testing.T) {
	cluster, err := kfake.NewCluster(kfake.NumBrokers(1))
	if err != nil {
		t.Fatal(err)
	}
	defer cluster.Close()
	k := newKafka(t, cluster, "")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	missing, err := k.MissingTopics(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != len(bus.AllTopics()) {
		t.Fatalf("empty cluster: %d missing, want all %d", len(missing), len(bus.AllTopics()))
	}
	if err := k.EnsureTopics(ctx, bus.TopicSettings{Partitions: 3, ReplicationFactor: 1, MinInsyncReplicas: 1}); err != nil {
		t.Fatal(err)
	}
	// Twice: creating what exists is not an error.
	if err := k.EnsureTopics(ctx, bus.TopicSettings{Partitions: 3, ReplicationFactor: 1, MinInsyncReplicas: 1}); err != nil {
		t.Fatalf("second EnsureTopics: %v", err)
	}
	if missing, err = k.MissingTopics(ctx); err != nil || len(missing) != 0 {
		t.Fatalf("after EnsureTopics: missing %v, err %v", missing, err)
	}
}

func TestKafkaSCRAMAuthenticates(t *testing.T) {
	cluster, err := kfake.NewCluster(kfake.NumBrokers(1), kfake.EnableSASL(),
		kfake.Superuser("SCRAM-SHA-512", "relay", "s3cret"))
	if err != nil {
		t.Fatal(err)
	}
	defer cluster.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	ping := func(password string) error {
		_, mechanism, err := bus.KafkaSecurity{SASLMechanism: "scram-sha-512",
			Username: "relay", Password: password}.Build()
		if err != nil {
			t.Fatal(err)
		}
		k, err := bus.NewKafka(bus.KafkaOptions{Brokers: cluster.ListenAddrs(), SASL: mechanism})
		if err != nil {
			t.Fatal(err)
		}
		defer k.Close()
		pctx, pcancel := context.WithTimeout(ctx, 3*time.Second)
		defer pcancel()
		return k.Ping(pctx)
	}
	if err := ping("s3cret"); err != nil {
		t.Fatalf("right password: %v", err)
	}
	if err := ping("wrong"); err == nil {
		t.Fatal("wrong password was accepted")
	}
}

func TestKafkaSecurityRefusesHalfConfigurations(t *testing.T) {
	cases := map[string]bus.KafkaSecurity{
		"unknown mechanism": {SASLMechanism: "gssapi"},
		"cert without key":  {TLS: true, CertFile: "/nonexistent/cert.pem"},
		"unreadable CA":     {TLS: true, CAFile: "/nonexistent/ca.pem"},
	}
	for name, s := range cases {
		if _, _, err := s.Build(); err == nil {
			t.Errorf("%s: built without an error", name)
		}
	}
	tlsConfig, mechanism, err := bus.KafkaSecurity{TLS: true, ServerName: "kafka-1"}.Build()
	if err != nil || tlsConfig == nil || tlsConfig.ServerName != "kafka-1" || mechanism != nil {
		t.Fatalf("plain TLS: %v %v %v", tlsConfig, mechanism, err)
	}
}

func TestNewKafkaNeedsBrokers(t *testing.T) {
	if _, err := bus.NewKafka(bus.KafkaOptions{}); err == nil {
		t.Fatal("built a Kafka adapter with no brokers")
	}
}

// An event whose own time is older than the delivery timeout must still be
// produced. Record.Timestamp used to carry the event time, and franz-go
// measures RecordDeliveryTimeout from a set Timestamp, so a replayed or
// backlogged event failed at once with "records have timed out before they
// were able to be produced" (the conformance fixture's fixed time exposed it
// once the clock passed it).
func TestAnOldEventIsStillProducedAndKeepsItsTime(t *testing.T) {
	cluster := newCluster(t)
	k := newKafka(t, cluster, "")
	when := time.Now().Add(-24 * time.Hour).UTC().Truncate(time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := k.Publish(ctx, bus.Record{Topic: bus.TopicMessagesSettled, Event: bus.Event{
		ID: "old-1", Key: []byte("k"), Type: "test.v1", Payload: []byte("x"), Time: when}}); err != nil {
		t.Fatalf("publishing a day-old event: %v", err)
	}
	var got time.Time
	consumeCtx, stop := context.WithCancel(ctx)
	err := k.Consume(consumeCtx, bus.ConsumeOptions{Group: "old-event", Topics: []bus.Topic{bus.TopicMessagesSettled}},
		func(_ context.Context, events []bus.Event) error {
			for _, e := range events {
				if e.ID == "old-1" {
					got = e.Time
					stop()
				}
			}
			return nil
		})
	if err != nil && consumeCtx.Err() == nil {
		t.Fatalf("consume: %v", err)
	}
	if !got.Equal(when) {
		t.Fatalf("event time = %v, want %v", got, when)
	}
}
