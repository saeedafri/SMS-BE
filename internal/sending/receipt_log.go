package sending

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/saeedafri/sms-be/internal/connector"
)

// ReceiptLog keeps every operator receipt on disk from the moment it arrives
// until it is settled, and lets the operator have its answer only once the
// receipt is on disk.
//
// Answering a receipt tells the operator it may forget it. Answered from
// memory, a process killed mid-campaign took every receipt still queued for
// settlement with it — 60,577 in a measured hard kill at 7,000 a second — and
// those delivered messages were later expired and refunded. Here a receipt
// is appended, flushed and synced in a group with everything that arrived in
// the same few milliseconds, then answered. A segment file is removed once
// every receipt in it is settled; whatever is left at boot is settled again,
// which is safe because settling is idempotent.
type ReceiptLog struct {
	dir     string
	settler *Settler
	logger  *slog.Logger
	in      chan loggedReceipt

	mu       sync.Mutex
	segments map[uint64]*receiptSegment
	current  *receiptSegment
	nextID   uint64
}

type loggedReceipt struct {
	Carrier string                   `json:"c"`
	Report  connector.DeliveryReport `json:"r"`
	ack     func()
}

type receiptSegment struct {
	id      uint64
	path    string
	file    *os.File
	writer  *bufio.Writer
	written int
	opened  time.Time
	pending int
	sealed  bool
}

const (
	// segmentReceipts and segmentAge bound one file, so a settled stretch of
	// receipts can be removed rather than the log growing for ever.
	segmentReceipts = 50_000
	segmentAge      = time.Minute
	// groupCommit is the longest a receipt waits for the next sync.
	groupCommit = 2 * time.Millisecond
)

// OpenReceiptLog opens the log in dir and hands every receipt a previous
// process left unsettled to settler.
func OpenReceiptLog(dir string, settler *Settler, logger *slog.Logger) (*ReceiptLog, int, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, 0, fmt.Errorf("receipt log: %w", err)
	}
	l := &ReceiptLog{dir: dir, settler: settler, logger: logger,
		in: make(chan loggedReceipt, 100_000), segments: map[uint64]*receiptSegment{}}
	replayed, err := l.replay()
	if err != nil {
		return nil, 0, err
	}
	return l, replayed, nil
}

// Append logs a receipt and calls ack once it is on disk. It blocks only when
// the log is a hundred thousand receipts behind, which slows the bind rather
// than dropping anything.
func (l *ReceiptLog) Append(carrier string, report connector.DeliveryReport, ack func()) {
	l.in <- loggedReceipt{Carrier: strings.ToUpper(carrier), Report: report, ack: ack}
}

// Run writes receipts as they arrive until ctx ends, then writes what is still
// waiting and returns.
func (l *ReceiptLog) Run(ctx context.Context) {
	var group []loggedReceipt
	for {
		select {
		case first := <-l.in:
			group = append(group[:0], first)
		case <-ctx.Done():
			group = group[:0] // the last group is already written
			for {
				select {
				case receipt := <-l.in:
					group = append(group, receipt)
					continue
				default:
				}
				break
			}
			l.commit(group)
			l.closeCurrent()
			return
		}
		deadline := time.After(groupCommit)
	gather:
		for len(group) < 5000 {
			select {
			case receipt := <-l.in:
				group = append(group, receipt)
			case <-deadline:
				break gather
			}
		}
		l.commit(group)
	}
}

// commit writes a group, syncs it, answers the operator for each receipt and
// hands them to the settler. A receipt that could not be written is not
// answered: the operator sends it again.
func (l *ReceiptLog) commit(group []loggedReceipt) {
	if len(group) == 0 {
		return
	}
	segment, err := l.segmentFor(len(group))
	if err == nil {
		for _, receipt := range group {
			line, _ := json.Marshal(receipt)
			if _, err = segment.writer.Write(append(line, '\n')); err != nil {
				break
			}
		}
	}
	if err == nil {
		if err = segment.writer.Flush(); err == nil {
			err = segment.file.Sync()
		}
	}
	if err != nil {
		if l.logger != nil {
			l.logger.Error("receipts not logged; not answered, the operator will send them again",
				"count", len(group), "error", err)
		}
		return
	}
	l.mu.Lock()
	segment.written += len(group)
	segment.pending += len(group)
	l.mu.Unlock()
	for _, receipt := range group {
		if receipt.ack != nil {
			receipt.ack()
		}
		l.settler.receipt(receipt.Carrier, receipt.Report, l.settledIn(segment.id))
	}
}

func (l *ReceiptLog) segmentFor(adding int) (*receiptSegment, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	current := l.current
	if current != nil && current.written+adding <= segmentReceipts && time.Since(current.opened) < segmentAge {
		return current, nil
	}
	if current != nil {
		l.sealLocked(current)
	}
	l.nextID++
	path := filepath.Join(l.dir, fmt.Sprintf("receipts-%020d.log", l.nextID))
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, fmt.Errorf("receipt log: %w", err)
	}
	segment := &receiptSegment{id: l.nextID, path: path, file: file,
		writer: bufio.NewWriterSize(file, 256<<10), opened: time.Now()}
	l.segments[segment.id] = segment
	l.current = segment
	return segment, nil
}

// sealLocked stops writing to a segment and removes it if nothing in it is
// still unsettled.
func (l *ReceiptLog) sealLocked(segment *receiptSegment) {
	segment.sealed = true
	if segment.file != nil {
		_ = segment.file.Close()
		segment.file = nil
	}
	l.removeIfSettledLocked(segment)
}

func (l *ReceiptLog) closeCurrent() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.current != nil {
		l.sealLocked(l.current)
		l.current = nil
	}
}

func (l *ReceiptLog) removeIfSettledLocked(segment *receiptSegment) {
	if segment.sealed && segment.pending == 0 {
		_ = os.Remove(segment.path)
		delete(l.segments, segment.id)
	}
}

// settledIn is called by the settler once a receipt from segment id is done
// with — settled, a replay, or given up on.
func (l *ReceiptLog) settledIn(id uint64) func() {
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if segment, ok := l.segments[id]; ok {
			segment.pending--
			l.removeIfSettledLocked(segment)
		}
	}
}

// replay hands the settler every receipt in the segments a previous process
// left, oldest first.
func (l *ReceiptLog) replay() (int, error) {
	paths, err := filepath.Glob(filepath.Join(l.dir, "receipts-*.log"))
	if err != nil {
		return 0, err
	}
	sort.Strings(paths)
	replayed := 0
	for _, path := range paths {
		id, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), "receipts-"), ".log"), 10, 64)
		if err != nil {
			continue
		}
		l.nextID = max(l.nextID, id)
		file, err := os.Open(path)
		if err != nil {
			return replayed, fmt.Errorf("receipt log: %w", err)
		}
		var receipts []loggedReceipt
		scanner := bufio.NewScanner(file)
		scanner.Buffer(make([]byte, 64<<10), 1<<20)
		for scanner.Scan() {
			var receipt loggedReceipt
			// A torn last line from a crash mid-write was never answered, so
			// the operator still has it: skipped.
			if json.Unmarshal(scanner.Bytes(), &receipt) == nil {
				receipts = append(receipts, receipt)
			}
		}
		_ = file.Close()
		segment := &receiptSegment{id: id, path: path, sealed: true, pending: len(receipts)}
		l.segments[id] = segment
		if len(receipts) == 0 {
			l.removeIfSettledLocked(segment)
			continue
		}
		for _, receipt := range receipts {
			l.settler.receipt(receipt.Carrier, receipt.Report, l.settledIn(id))
		}
		replayed += len(receipts)
	}
	return replayed, nil
}
