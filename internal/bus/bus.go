// Package bus is the port the send pipeline will hand durable events through
// once Relay runs on more than one server: accepted sends, submit outcomes,
// delivery receipts, settled outcomes and webhook events.
//
// Today every stage runs in one process and hands work over in memory, with
// the fsync'd send journal and receipt log as the durability story. That stays
// the default (BUS_DRIVER=local). The Kafka adapter exists so the multi-node
// step is a configuration change and a cutover, not a build: see
// deploy/multinode/RUNBOOK.md.
//
// The contract every adapter keeps, and that bustest checks:
//
//   - Publish returns only once every record is durable in the adapter's own
//     terms (Kafka: acks=all against min.insync.replicas). An error means some
//     records may or may not be stored; the caller retries with the same IDs.
//   - Records with the same Key are delivered in the order they were published.
//   - Delivery is at least once. A handler sees a record again after a failure
//     or a crash before its offset was committed, so consumers must be
//     idempotent by Event.ID (see Dedup), never by arrival.
//   - An offset is committed only after the handler returned nil for it, so a
//     restarted consumer resumes from the first record not yet handled.
package bus

import (
	"context"
	"errors"
	"time"
)

// Topic is a logical topic name. The Kafka adapter prefixes it
// (KAFKA_TOPIC_PREFIX) so several environments can share one cluster.
type Topic string

// The topics the pipeline stages will hand events through. Keys are chosen for
// the order that matters to the consumer: a tenant's sends and outcomes in the
// order they happened, a bind's submits in the order they went on the wire, a
// receipt by the operator reference that settlement looks it up by.
const (
	// TopicSendsAccepted carries every send the API or a campaign page
	// accepted, after its money is held. Key: tenant id.
	TopicSendsAccepted Topic = "sends.accepted"
	// TopicSendsSubmitted carries what an operator or RCS gateway answered to
	// a submit. Key: connection (bind) id.
	TopicSendsSubmitted Topic = "sends.submitted"
	// TopicReceiptsRaw carries delivery receipts as received, acknowledged to
	// the operator only once this publish returned. Key: carrier + operator
	// reference, so the node a receipt arrived on does not matter.
	TopicReceiptsRaw Topic = "receipts.raw"
	// TopicMessagesSettled carries final states (delivered, undelivered,
	// expired, rejected) once the money moved. Key: tenant id.
	TopicMessagesSettled Topic = "messages.settled"
	// TopicWebhooksOut carries customer webhook events to the delivery
	// workers. Key: webhook endpoint id, so one slow endpoint stalls only its
	// own partition.
	TopicWebhooksOut Topic = "webhooks.out"
	// TopicBindsState is compacted: the latest owner and status per bind, for
	// dashboards and for a node taking a bind over. Key: connection id.
	TopicBindsState Topic = "binds.state"
	// TopicNodesConfig is compacted: runtime flags every node reads (adapter
	// choice, shadow switches) once config moves off env files. Key: flag name.
	TopicNodesConfig Topic = "nodes.config"
)

// DeadLetterSuffix is appended to a topic for the records a consumer gave up
// on (ConsumeOptions.DeadLetter).
const DeadLetterSuffix = ".dlq"

// DeadLetter is the dead-letter topic of t.
func DeadLetter(t Topic) Topic { return t + DeadLetterSuffix }

// TopicSpec is how a topic is created. deploy/multinode/kafka/create-topics.sh
// creates exactly these; a test keeps the two in step.
type TopicSpec struct {
	Topic Topic
	// Compacted topics keep the latest record per key forever; the rest are
	// deleted after Retention.
	Compacted bool
	Retention time.Duration
	// DeadLetter says the topic is consumed with a dead-letter topic beside it.
	DeadLetter bool
}

// DeadLetterRetention is how long a parked record waits for someone to look.
// Longer than the stream itself: a poison record is found by a human, and
// humans take weekends.
const DeadLetterRetention = 14 * 24 * time.Hour

// Catalogue is every topic Relay uses. Retention is short on purpose: the
// stream is a hand-off between stages and a replay window, not the archive.
// The archive is the outcome store (documentation/architecture-study,
// technology-comparison.md §3.2); keeping the raw stream longer multiplies
// broker disk by the replication factor for no reader.
var Catalogue = []TopicSpec{
	{Topic: TopicSendsAccepted, Retention: 72 * time.Hour, DeadLetter: true},
	{Topic: TopicSendsSubmitted, Retention: 72 * time.Hour, DeadLetter: true},
	{Topic: TopicReceiptsRaw, Retention: 72 * time.Hour, DeadLetter: true},
	{Topic: TopicMessagesSettled, Retention: 7 * 24 * time.Hour, DeadLetter: true},
	{Topic: TopicWebhooksOut, Retention: 72 * time.Hour, DeadLetter: true},
	{Topic: TopicBindsState, Compacted: true},
	{Topic: TopicNodesConfig, Compacted: true},
}

// AllTopics is every topic in the catalogue with its dead-letter topics.
func AllTopics() []Topic {
	var topics []Topic
	for _, spec := range Catalogue {
		topics = append(topics, spec.Topic)
		if spec.DeadLetter {
			topics = append(topics, DeadLetter(spec.Topic))
		}
	}
	return topics
}

// Event is one durable fact handed between stages.
type Event struct {
	// ID is the idempotency id: stable across every retry of the same fact
	// (a message id plus its state, a receipt's carrier and reference), so a
	// consumer that sees it twice can tell. Required.
	ID string
	// Key orders: records with the same key are delivered in publish order.
	// Empty spreads records across partitions with no order between them.
	Key []byte
	// Type names the payload's schema, versioned ("message.settled.v1"), so a
	// consumer can refuse what it does not understand instead of guessing.
	Type    string
	Payload []byte
	// Time is when the fact happened. Kafka keeps milliseconds.
	Time time.Time

	// Set on consume.
	Topic     Topic
	Partition int32
	Offset    int64
}

// Record is an event bound for a topic.
type Record struct {
	Topic Topic
	Event Event
}

// Handler processes a batch of records from one partition, in order. Returning
// nil commits them; an error has the batch delivered again.
type Handler func(ctx context.Context, events []Event) error

// ConsumeOptions says what to consume and what to do with a record that keeps
// failing.
type ConsumeOptions struct {
	// Group is the consumer group. Every group sees every record; members of
	// one group share the partitions.
	Group  string
	Topics []Topic
	// MaxBatch bounds the records handed to one Handler call. Default 500.
	MaxBatch int
	// MaxAttempts is how often a failing batch is tried. 0 tries until it
	// succeeds or ctx ends, which is right when a failure means a dependency
	// is down; a poison record then stalls its partition, which is loud.
	MaxAttempts int
	// DeadLetter, with MaxAttempts, retries a failing batch one record at a
	// time and parks the records that still fail on the topic's dead-letter
	// topic, then moves on. Without it, running out of attempts stops Consume
	// with an error and nothing past the failure is committed.
	DeadLetter bool
	// RetryBackoff is the first wait between attempts, doubling to 30 s.
	// Default 200 ms.
	RetryBackoff time.Duration
}

// Bus is the port. Adapters: Local (in process) and Kafka.
type Bus interface {
	// Publish stores records durably; see the package comment for what an
	// error means.
	Publish(ctx context.Context, records ...Record) error
	// Consume hands records to h until ctx ends or a batch runs out of
	// attempts. It returns nil when ctx ended, having committed everything
	// handled.
	Consume(ctx context.Context, opts ConsumeOptions, h Handler) error
	// Driver names the adapter: "local" or "kafka".
	Driver() string
	Close() error
}

// ErrClosed is a call on a closed bus.
var ErrClosed = errors.New("bus: closed")

// ErrInvalid is a call the contract refuses: a record without an ID, a
// consumer without a group.
var ErrInvalid = errors.New("bus: invalid")

func validate(records []Record) error {
	for _, r := range records {
		if r.Topic == "" {
			return errors.Join(ErrInvalid, errors.New("bus: record without a topic"))
		}
		if r.Event.ID == "" {
			// Without an id no consumer can be idempotent, and the
			// at-least-once contract turns into duplicates downstream.
			return errors.Join(ErrInvalid, errors.New("bus: record without an event id"))
		}
	}
	return nil
}

func (o ConsumeOptions) withDefaults() (ConsumeOptions, error) {
	if o.Group == "" || len(o.Topics) == 0 {
		return o, errors.Join(ErrInvalid, errors.New("bus: consume needs a group and topics"))
	}
	if o.MaxBatch <= 0 {
		o.MaxBatch = 500
	}
	if o.RetryBackoff <= 0 {
		o.RetryBackoff = 200 * time.Millisecond
	}
	if o.DeadLetter && o.MaxAttempts <= 0 {
		return o, errors.Join(ErrInvalid, errors.New("bus: dead-lettering needs MaxAttempts"))
	}
	return o, nil
}

const maxRetryBackoff = 30 * time.Second

// sleep waits d or until ctx ends, reporting whether ctx is still live.
func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// ErrAttemptsExhausted is Consume stopping on a batch that failed MaxAttempts
// times with no dead-letter topic to park it on.
var ErrAttemptsExhausted = errors.New("bus: batch failed every attempt")

// handleWithRetry is the retry and dead-letter policy both adapters share, so
// the semantics cannot drift between them. It returns nil when the batch is
// done with (handled or parked) and may be committed, ctx.Err() when ctx
// ended first, or ErrAttemptsExhausted.
func handleWithRetry(ctx context.Context, opts ConsumeOptions, h Handler, batch []Event,
	park func(ctx context.Context, events []Event) error) error {
	err := attempt(ctx, opts, h, batch)
	if err == nil || ctx.Err() != nil {
		return err
	}
	if !opts.DeadLetter {
		return errors.Join(ErrAttemptsExhausted, err)
	}
	// One record at a time, so only the records that really fail are parked
	// and the good ones around them are handled.
	for i := range batch {
		single := batch[i : i+1]
		if err := attempt(ctx, opts, h, single); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if perr := park(ctx, single); perr != nil {
				// Not parked means not handled: stop rather than commit a
				// record that went nowhere.
				return errors.Join(ErrAttemptsExhausted, err, perr)
			}
		}
	}
	return nil
}

func attempt(ctx context.Context, opts ConsumeOptions, h Handler, batch []Event) error {
	backoff := opts.RetryBackoff
	var err error
	for n := 1; ; n++ {
		// Nothing is handed out once ctx has ended: a handler called after
		// shutdown began could act on records the caller believes it stopped
		// before.
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err = h(ctx, batch); err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if opts.MaxAttempts > 0 && n >= opts.MaxAttempts {
			return err
		}
		if !sleep(ctx, backoff) {
			return ctx.Err()
		}
		backoff = min(backoff*2, maxRetryBackoff)
	}
}

// deadLetters copies events to their dead-letter topics, keeping the id so the
// record can be replayed onto its topic and still be recognised.
func deadLetters(events []Event) []Record {
	records := make([]Record, len(events))
	for i, e := range events {
		parked := e
		parked.Topic, parked.Partition, parked.Offset = "", 0, 0
		records[i] = Record{Topic: DeadLetter(e.Topic), Event: parked}
	}
	return records
}
