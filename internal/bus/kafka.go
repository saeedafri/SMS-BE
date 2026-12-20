package bus

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"github.com/twmb/franz-go/pkg/sasl"
)

// KafkaOptions configures the Kafka adapter. Every field but Brokers has a
// default that is right for production.
type KafkaOptions struct {
	Brokers  []string
	ClientID string
	// TopicPrefix is put in front of every logical topic ("relay." gives
	// relay.sends.accepted), so staging and production can share a cluster
	// without reading each other's records.
	TopicPrefix string
	TLS         *tls.Config    // nil: plaintext
	SASL        sasl.Mechanism // nil: no authentication
	// TransactionalID, when set, makes every Publish one Kafka transaction:
	// all of its records become visible to consumers together or not at all.
	// Unique per producing process (relay-<NODE_ID>): two live producers with
	// one id fence each other. Empty: idempotent producer only, which still
	// never duplicates a record on a retry.
	TransactionalID string
	// DeliveryTimeout bounds how long Publish keeps retrying a record before
	// returning an error. Default 30 s.
	DeliveryTimeout time.Duration
	Logger          *slog.Logger
}

// Kafka is the adapter for Apache Kafka (4.x, KRaft) and anything that speaks
// its protocol (Redpanda, WarpStream), through franz-go.
//
// The producer is idempotent and waits for acks=all: the leader answers only
// once every in-sync replica has the record, and the topics are created with
// min.insync.replicas=2 of 3, so an answered Publish survives losing a broker.
// Kafka does not fsync each record (flush.messages is unbounded by default);
// it relies on that replication, which is why one broker is never a
// production cluster.
type Kafka struct {
	opts     KafkaOptions
	producer *kgo.Client
	// txn serialises transactions: one producer runs one transaction at a time.
	txn    sync.Mutex
	closed chan struct{}
	once   sync.Once
}

// NewKafka builds the producer. It does not dial: Ping does, and Publish
// dials on first use, so a cluster that is down at boot costs a warning, not
// the process.
func NewKafka(opts KafkaOptions) (*Kafka, error) {
	if len(opts.Brokers) == 0 {
		return nil, errors.New("bus: kafka needs at least one broker")
	}
	if opts.ClientID == "" {
		opts.ClientID = "relay"
	}
	if opts.DeliveryTimeout <= 0 {
		opts.DeliveryTimeout = 30 * time.Second
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	producerOpts := append(opts.common(),
		// Explicit, though franz-go's idempotent producer already implies it:
		// acks=all is the durability promise this adapter makes.
		kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.ProducerBatchCompression(kgo.ZstdCompression(), kgo.Lz4Compression(), kgo.NoCompression()),
		kgo.RecordDeliveryTimeout(opts.DeliveryTimeout),
	)
	if opts.TransactionalID != "" {
		producerOpts = append(producerOpts, kgo.TransactionalID(opts.TransactionalID),
			kgo.TransactionTimeout(time.Minute))
	}
	producer, err := kgo.NewClient(producerOpts...)
	if err != nil {
		return nil, fmt.Errorf("bus: kafka producer: %w", err)
	}
	return &Kafka{opts: opts, producer: producer, closed: make(chan struct{})}, nil
}

func (k KafkaOptions) common() []kgo.Opt {
	o := []kgo.Opt{
		kgo.SeedBrokers(k.Brokers...),
		kgo.ClientID(k.ClientID),
		kgo.WithLogger(kgoLogger{k.Logger}),
	}
	if k.TLS != nil {
		o = append(o, kgo.DialTLSConfig(k.TLS))
	}
	if k.SASL != nil {
		o = append(o, kgo.SASL(k.SASL))
	}
	return o
}

func (k *Kafka) Driver() string { return "kafka" }

// Name is the topic as it exists on the cluster.
func (k *Kafka) Name(t Topic) string { return k.opts.TopicPrefix + string(t) }

func (k *Kafka) logical(name string) Topic {
	return Topic(strings.TrimPrefix(name, k.opts.TopicPrefix))
}

// Ping reaches a broker.
func (k *Kafka) Ping(ctx context.Context) error { return k.producer.Ping(ctx) }

func (k *Kafka) Close() error {
	k.once.Do(func() {
		close(k.closed)
		k.producer.Close()
	})
	return nil
}

const (
	headerID   = "relay-id"
	headerType = "relay-type"
	headerTime = "relay-time"
)

func (k *Kafka) Publish(ctx context.Context, records ...Record) error {
	select {
	case <-k.closed:
		return ErrClosed
	default:
	}
	if err := validate(records); err != nil {
		return err
	}
	if len(records) == 0 {
		return nil
	}
	out := make([]*kgo.Record, len(records))
	for i, r := range records {
		e := r.Event
		// The event's own time travels in a header, not in Record.Timestamp:
		// franz-go measures RecordDeliveryTimeout from a set Timestamp, so any
		// event older than the timeout (a replay, an outcome for an old
		// message, a backlog after an outage) failed at once with "records
		// have timed out before they were able to be produced". Left zero,
		// the client stamps the record when it is produced.
		headers := []kgo.RecordHeader{
			{Key: headerID, Value: []byte(e.ID)},
			{Key: headerType, Value: []byte(e.Type)},
		}
		if !e.Time.IsZero() {
			headers = append(headers, kgo.RecordHeader{Key: headerTime,
				Value: []byte(e.Time.UTC().Format(time.RFC3339Nano))})
		}
		out[i] = &kgo.Record{Topic: k.Name(r.Topic), Key: e.Key, Value: e.Payload, Headers: headers}
	}
	if k.opts.TransactionalID == "" {
		return k.producer.ProduceSync(ctx, out...).FirstErr()
	}
	k.txn.Lock()
	defer k.txn.Unlock()
	if err := k.producer.BeginTransaction(); err != nil {
		return fmt.Errorf("bus: begin transaction: %w", err)
	}
	if err := k.producer.ProduceSync(ctx, out...).FirstErr(); err != nil {
		k.abort()
		return err
	}
	if err := k.producer.EndTransaction(ctx, kgo.TryCommit); err != nil {
		// Unknown whether it committed. Aborting is what franz-go permits
		// after the abortable errors; after the others the next
		// BeginTransaction reports the producer's state. Either way the
		// caller retries with the same ids and the consumer dedups.
		k.abort()
		return fmt.Errorf("bus: commit transaction: %w", err)
	}
	return nil
}

func (k *Kafka) abort() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := k.producer.AbortBufferedRecords(ctx); err != nil {
		k.opts.Logger.Warn("bus: abort buffered records", "error", err)
	}
	if err := k.producer.EndTransaction(ctx, kgo.TryAbort); err != nil {
		k.opts.Logger.Warn("bus: abort transaction", "error", err)
	}
}

// Consume joins the group with its own client and commits by hand after each
// batch is handled. Rebalances wait while a poll is being handled
// (BlockRebalanceOnPoll), so a partition never moves to another member with
// records handled and not committed — the window where at-least-once turns
// into a burst of redeliveries.
func (k *Kafka) Consume(ctx context.Context, opts ConsumeOptions, h Handler) error {
	opts, err := opts.withDefaults()
	if err != nil {
		return err
	}
	names := make([]string, len(opts.Topics))
	for i, t := range opts.Topics {
		names[i] = k.Name(t)
	}
	cl, err := kgo.NewClient(append(k.opts.common(),
		kgo.ConsumerGroup(opts.Group),
		kgo.ConsumeTopics(names...),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
		// A new group starts at the oldest record kept, not the newest: a
		// consumer added during cutover must see the backlog it is replacing.
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		// Records of an aborted or open transaction are never handed out.
		kgo.FetchIsolationLevel(kgo.ReadCommitted()),
	)...)
	if err != nil {
		return fmt.Errorf("bus: kafka consumer: %w", err)
	}
	defer cl.CloseAllowingRebalance()

	park := func(ctx context.Context, events []Event) error {
		return k.Publish(ctx, deadLetters(events)...)
	}
	for {
		fetches := cl.PollRecords(ctx, opts.MaxBatch)
		if ctx.Err() != nil || fetches.IsClientClosed() {
			return nil
		}
		for _, fe := range fetches.Errors() {
			// Fetch errors are retried by the client; they are logged so a
			// partition that keeps failing is visible.
			k.opts.Logger.Warn("bus: fetch", "topic", fe.Topic, "partition", fe.Partition, "error", fe.Err)
		}
		var done []*kgo.Record
		var stop error
		fetches.EachPartition(func(p kgo.FetchTopicPartition) {
			if stop != nil {
				return
			}
			for start := 0; start < len(p.Records); start += opts.MaxBatch {
				chunk := p.Records[start:min(start+opts.MaxBatch, len(p.Records))]
				events := make([]Event, len(chunk))
				for i, r := range chunk {
					events[i] = k.event(r)
				}
				if err := handleWithRetry(ctx, opts, h, events, park); err != nil {
					stop = err
					return
				}
				done = append(done, chunk[len(chunk)-1])
			}
		})
		// Committed even when stopping: what was handled is not handed out
		// again to the next member. With a context of its own, because the
		// caller's may be the reason for stopping.
		if len(done) > 0 {
			commitCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			if err := cl.CommitRecords(commitCtx, done...); err != nil {
				// Not fatal: commits are cumulative, so the next one covers
				// these, and a crash first only redelivers them.
				k.opts.Logger.Warn("bus: commit", "group", opts.Group, "error", err)
			}
			cancel()
		}
		cl.AllowRebalance()
		if stop != nil {
			if ctx.Err() != nil {
				return nil
			}
			return stop
		}
	}
}

func (k *Kafka) event(r *kgo.Record) Event {
	e := Event{Key: r.Key, Payload: r.Value, Time: r.Timestamp,
		Topic: k.logical(r.Topic), Partition: r.Partition, Offset: r.Offset}
	for _, h := range r.Headers {
		switch h.Key {
		case headerID:
			e.ID = string(h.Value)
		case headerType:
			e.Type = string(h.Value)
		case headerTime:
			// Records written before the header existed keep their record
			// timestamp as the event time.
			if t, err := time.Parse(time.RFC3339Nano, string(h.Value)); err == nil {
				e.Time = t
			}
		}
	}
	return e
}

// TopicSettings is how EnsureTopics creates topics.
type TopicSettings struct {
	Partitions        int32
	ReplicationFactor int16
	MinInsyncReplicas int
}

// EnsureTopics creates every catalogue topic that does not exist, with the
// same settings deploy/multinode/kafka/create-topics.sh uses. Existing topics
// are left as they are. The script is the production path; this is for tests
// and a first boot against an empty development cluster (KAFKA_CREATE_TOPICS).
func (k *Kafka) EnsureTopics(ctx context.Context, s TopicSettings) error {
	req := kmsg.NewPtrCreateTopicsRequest()
	req.TimeoutMillis = 30_000
	for _, spec := range Catalogue {
		req.Topics = append(req.Topics, k.createTopic(spec.Topic, spec.Compacted, spec.Retention, s))
		if spec.DeadLetter {
			req.Topics = append(req.Topics, k.createTopic(DeadLetter(spec.Topic), false,
				DeadLetterRetention, TopicSettings{Partitions: min(s.Partitions, 3),
					ReplicationFactor: s.ReplicationFactor, MinInsyncReplicas: s.MinInsyncReplicas}))
		}
	}
	resp, err := req.RequestWith(ctx, k.producer)
	if err != nil {
		return fmt.Errorf("bus: create topics: %w", err)
	}
	var errs []error
	for _, t := range resp.Topics {
		if err := kerr.ErrorForCode(t.ErrorCode); err != nil && !errors.Is(err, kerr.TopicAlreadyExists) {
			errs = append(errs, fmt.Errorf("bus: create topic %s: %w", t.Topic, err))
		}
	}
	return errors.Join(errs...)
}

func (k *Kafka) createTopic(t Topic, compacted bool, retention time.Duration, s TopicSettings) kmsg.CreateTopicsRequestTopic {
	topic := kmsg.NewCreateTopicsRequestTopic()
	topic.Topic = k.Name(t)
	topic.NumPartitions = s.Partitions
	topic.ReplicationFactor = s.ReplicationFactor
	config := func(name, value string) {
		c := kmsg.NewCreateTopicsRequestTopicConfig()
		c.Name, c.Value = name, kmsg.StringPtr(value)
		topic.Configs = append(topic.Configs, c)
	}
	config("min.insync.replicas", fmt.Sprint(s.MinInsyncReplicas))
	config("compression.type", "producer")
	if compacted {
		config("cleanup.policy", "compact")
	} else {
		config("cleanup.policy", "delete")
		config("retention.ms", fmt.Sprint(retention.Milliseconds()))
	}
	return topic
}

// MissingTopics names the catalogue topics the cluster does not have, so boot
// can say which ones the bootstrap script has not created yet.
func (k *Kafka) MissingTopics(ctx context.Context) ([]string, error) {
	req := kmsg.NewPtrMetadataRequest()
	for _, t := range AllTopics() {
		rt := kmsg.NewMetadataRequestTopic()
		rt.Topic = kmsg.StringPtr(k.Name(t))
		req.Topics = append(req.Topics, rt)
	}
	req.AllowAutoTopicCreation = false
	resp, err := req.RequestWith(ctx, k.producer)
	if err != nil {
		return nil, fmt.Errorf("bus: metadata: %w", err)
	}
	var missing []string
	for _, t := range resp.Topics {
		if errors.Is(kerr.ErrorForCode(t.ErrorCode), kerr.UnknownTopicOrPartition) && t.Topic != nil {
			missing = append(missing, *t.Topic)
		}
	}
	return missing, nil
}

// kgoLogger puts franz-go's warnings and errors in the process log. Info and
// below are connection chatter that would drown the send path's own lines.
type kgoLogger struct{ l *slog.Logger }

func (g kgoLogger) Level() kgo.LogLevel { return kgo.LogLevelWarn }

func (g kgoLogger) Log(level kgo.LogLevel, msg string, keyvals ...any) {
	switch level {
	case kgo.LogLevelError:
		g.l.Error("kafka: "+msg, keyvals...)
	default:
		g.l.Warn("kafka: "+msg, keyvals...)
	}
}
