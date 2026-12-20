package bus

import (
	"context"
	"errors"
	"hash/fnv"
	"sync"
	"sync/atomic"
)

// Local is the in-process adapter: partitioned logs in memory with consumer
// groups and committed offsets, so it keeps the same contract as Kafka and
// passes the same conformance suite.
//
// It is what BUS_DRIVER=local selects, and on a single node nothing publishes
// to it: the send path still hands work over directly and relies on the send
// journal and receipt log for durability. Its records do not survive the
// process, which is why it is never a replacement for those two files, only a
// stand-in that lets code written against the port run and be tested on one
// node.
type Local struct {
	b      *localBroker
	closed atomic.Bool
}

// LocalOptions sizes the in-memory log.
type LocalOptions struct {
	// Partitions per topic. Default 8.
	Partitions int
	// Retention is the records kept per partition; older ones are dropped as
	// Kafka drops them after retention.ms, and a consumer that fell behind
	// resumes at the oldest kept. Default 100,000.
	Retention int
}

type localBroker struct {
	partitions int
	retention  int

	mu        sync.Mutex
	topics    map[Topic][]*localPartition
	committed map[string]map[Topic][]int64
	claimed   map[string]map[Topic][]bool
	// changed is closed and replaced whenever there may be new work: a
	// publish, a commit, a claim released.
	changed chan struct{}
	rr      uint32
}

type localPartition struct {
	base   int64 // offset of events[0]
	events []Event
}

// NewLocal returns an empty in-process bus.
func NewLocal(opts LocalOptions) *Local {
	if opts.Partitions <= 0 {
		opts.Partitions = 8
	}
	if opts.Retention <= 0 {
		opts.Retention = 100_000
	}
	return &Local{b: &localBroker{partitions: opts.Partitions, retention: opts.Retention,
		topics: map[Topic][]*localPartition{}, committed: map[string]map[Topic][]int64{},
		claimed: map[string]map[Topic][]bool{}, changed: make(chan struct{})}}
}

// Connect returns another handle on the same log, as a second process would
// get a second client of the same cluster. Closing it leaves the log alone.
func (l *Local) Connect() *Local { return &Local{b: l.b} }

func (l *Local) Driver() string { return "local" }

func (l *Local) Close() error {
	l.closed.Store(true)
	l.b.mu.Lock()
	l.b.notifyLocked()
	l.b.mu.Unlock()
	return nil
}

func (l *Local) Publish(ctx context.Context, records ...Record) error {
	if l.closed.Load() {
		return ErrClosed
	}
	if err := validate(records); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	b := l.b
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, r := range records {
		parts := b.topicLocked(r.Topic)
		p := b.partitionFor(r.Event.Key)
		part := parts[p]
		e := r.Event
		e.Topic, e.Partition, e.Offset = r.Topic, int32(p), part.base+int64(len(part.events))
		e.Key = append([]byte(nil), e.Key...)
		e.Payload = append([]byte(nil), e.Payload...)
		part.events = append(part.events, e)
		if over := len(part.events) - b.retention; over > 0 {
			part.events = append(part.events[:0:0], part.events[over:]...)
			part.base += int64(over)
		}
	}
	b.notifyLocked()
	return nil
}

func (b *localBroker) topicLocked(t Topic) []*localPartition {
	parts, ok := b.topics[t]
	if !ok {
		parts = make([]*localPartition, b.partitions)
		for i := range parts {
			parts[i] = &localPartition{}
		}
		b.topics[t] = parts
	}
	return parts
}

func (b *localBroker) partitionFor(key []byte) int {
	if len(key) == 0 {
		b.rr++
		return int(b.rr % uint32(b.partitions))
	}
	h := fnv.New32a()
	_, _ = h.Write(key)
	return int(h.Sum32() % uint32(b.partitions))
}

func (b *localBroker) notifyLocked() {
	close(b.changed)
	b.changed = make(chan struct{})
}

// localWork is one partition's batch, claimed by one consumer of its group.
type localWork struct {
	topic     Topic
	partition int
	events    []Event
}

// claim finds a partition of the group's topics with records past the
// committed offset that no other member is handling, and claims it. A claim
// lasts one batch, so members of one group share partitions and a
// partition's records are still handled one batch at a time, in order.
func (b *localBroker) claim(group string, topics []Topic, maxBatch int) (*localWork, <-chan struct{}) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.committed[group] == nil {
		b.committed[group] = map[Topic][]int64{}
		b.claimed[group] = map[Topic][]bool{}
	}
	b.rr++
	start := int(b.rr)
	for ti := range topics {
		t := topics[(start+ti)%len(topics)]
		parts := b.topicLocked(t)
		committed, claimed := b.committed[group][t], b.claimed[group][t]
		if committed == nil {
			committed, claimed = make([]int64, len(parts)), make([]bool, len(parts))
			b.committed[group][t], b.claimed[group][t] = committed, claimed
		}
		for pi := range parts {
			p := (start + pi) % len(parts)
			part := parts[p]
			if claimed[p] {
				continue
			}
			from := max(committed[p], part.base) // fell behind retention: oldest kept
			end := part.base + int64(len(part.events))
			if from >= end {
				continue
			}
			n := min(end-from, int64(maxBatch))
			i := from - part.base
			claimed[p] = true
			return &localWork{topic: t, partition: p,
				events: append([]Event(nil), part.events[i:i+n]...)}, nil
		}
	}
	return nil, b.changed
}

func (b *localBroker) finish(group string, w *localWork, commit bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if commit {
		b.committed[group][w.topic][w.partition] = w.events[len(w.events)-1].Offset + 1
	}
	b.claimed[group][w.topic][w.partition] = false
	b.notifyLocked()
}

func (l *Local) Consume(ctx context.Context, opts ConsumeOptions, h Handler) error {
	opts, err := opts.withDefaults()
	if err != nil {
		return err
	}
	park := func(ctx context.Context, events []Event) error {
		return l.Publish(ctx, deadLetters(events)...)
	}
	for {
		if ctx.Err() != nil {
			return nil
		}
		if l.closed.Load() {
			return ErrClosed
		}
		work, changed := l.b.claim(opts.Group, opts.Topics, opts.MaxBatch)
		if work == nil {
			select {
			case <-changed:
			case <-ctx.Done():
				return nil
			}
			continue
		}
		err := handleWithRetry(ctx, opts, h, work.events, park)
		l.b.finish(opts.Group, work, err == nil)
		if err != nil {
			if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
				return nil
			}
			return err
		}
	}
}
