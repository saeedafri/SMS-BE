package bus

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

// Shadow publishes copies of what the single-node pipeline already did, for
// the cutover's verification step (BUS_SHADOW_PUBLISH; RUNBOOK.md): a Kafka
// consumer counts what arrives and the counts are compared with ClickHouse
// before anything reads from the bus for real.
//
// A shadow must never slow or fail the thing it copies. Offer never blocks:
// when the buffer is full, or the bus is down and the buffer has filled, the
// record is dropped and counted. A shadow that held a receipt up to wait for
// Kafka would have made Kafka a dependency of settlement on the day it was
// meant to be only observed.
type Shadow struct {
	bus    Bus
	logger *slog.Logger
	in     chan Record

	Published atomic.Int64
	Dropped   atomic.Int64 // buffer full or closed
	Failed    atomic.Int64 // Publish returned an error

	closeOnce sync.Once
	closing   chan struct{}
	done      chan struct{}
}

const (
	shadowBatch   = 500
	shadowLinger  = 50 * time.Millisecond
	shadowTimeout = 10 * time.Second
)

// NewShadow starts a shadow publisher over b with room for buffer records.
func NewShadow(b Bus, buffer int, logger *slog.Logger) *Shadow {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	s := &Shadow{bus: b, logger: logger, in: make(chan Record, max(buffer, 1)),
		closing: make(chan struct{}), done: make(chan struct{})}
	go s.run()
	return s
}

// Offer queues a record and returns at once; false means it was dropped. A
// nil Shadow drops everything, so call sites need no flag of their own.
func (s *Shadow) Offer(r Record) bool {
	if s == nil {
		return false
	}
	select {
	case <-s.closing:
		s.Dropped.Add(1)
		return false
	default:
	}
	select {
	case s.in <- r:
		return true
	default:
		s.Dropped.Add(1)
		return false
	}
}

// Close publishes what is buffered, waiting at most wait, then stops.
func (s *Shadow) Close(wait time.Duration) {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() { close(s.closing) })
	select {
	case <-s.done:
	case <-time.After(wait):
		s.logger.Warn("bus shadow: closed with records unpublished", "buffered", len(s.in))
	}
}

func (s *Shadow) run() {
	defer close(s.done)
	batch := make([]Record, 0, shadowBatch)
	ticker := time.NewTicker(shadowLinger)
	defer ticker.Stop()
	lastWarn := time.Time{}
	flush := func() {
		if len(batch) == 0 {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), shadowTimeout)
		err := s.bus.Publish(ctx, batch...)
		cancel()
		if err != nil {
			// Dropped, not retried: the buffer behind this batch is the
			// real traffic's copy and must keep moving. The counters say
			// how much the shadow missed, which is what verification reads.
			s.Failed.Add(int64(len(batch)))
			if time.Since(lastWarn) > time.Minute {
				lastWarn = time.Now()
				s.logger.Warn("bus shadow: publish failed; records dropped", "records", len(batch),
					"failed_total", s.Failed.Load(), "error", err)
			}
		} else {
			s.Published.Add(int64(len(batch)))
		}
		batch = batch[:0]
	}
	for {
		select {
		case r := <-s.in:
			batch = append(batch, r)
			if len(batch) >= shadowBatch {
				flush()
			}
		case <-ticker.C:
			flush()
		case <-s.closing:
			for {
				select {
				case r := <-s.in:
					batch = append(batch, r)
					if len(batch) >= shadowBatch {
						flush()
					}
					continue
				default:
				}
				break
			}
			flush()
			return
		}
	}
}
