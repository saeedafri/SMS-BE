package main

// The strict end of every RCS run. A load test that only reports throughput
// can pass while Relay charges a message twice, sends one twice, or loses a
// receipt; on the 10-crore day any of those is a customer's money or a
// customer's customer getting the same message twice. So each run ends with
// the books balanced three ways (the carrier's, the campaigns' and the
// wallet's) and exits non-zero on any line that does not.

import (
	"context"
	"fmt"
	"math/bits"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgxpool"
)

// bitPage holds 2^20 numbers, 128 KiB.
type bitPage [1 << 14]uint64

const pageBits = 20

// numberSet is a set of (group, msisdn) pairs, a paged bitset per group.
// 10 crore sends are 10 crore pairs: as Go map entries that is several GB on
// the machine that also runs the stack, as bits it is ~13 MB. Numbers are
// consecutive ranges here (+9198..., +9191...), so pages are dense. A number
// that is not all digits falls back to a map. Not safe for concurrent use.
type numberSet struct {
	pages map[string]map[uint64]*bitPage
	other map[string]bool
}

// swap sets the pair's membership to on and reports whether it was a member.
func (s *numberSet) swap(group, msisdn string, on bool) bool {
	n, err := strconv.ParseUint(strings.TrimPrefix(msisdn, "+"), 10, 64)
	if err != nil {
		key := group + "\x00" + msisdn
		was := s.other[key]
		if on {
			if s.other == nil {
				s.other = map[string]bool{}
			}
			s.other[key] = true
		} else {
			delete(s.other, key)
		}
		return was
	}
	if s.pages == nil {
		s.pages = map[string]map[uint64]*bitPage{}
	}
	pages := s.pages[group]
	if pages == nil {
		if !on {
			return false
		}
		pages = map[uint64]*bitPage{}
		s.pages[group] = pages
	}
	page := pages[n>>pageBits]
	if page == nil {
		if !on {
			return false
		}
		page = &bitPage{}
		pages[n>>pageBits] = page
	}
	offset := n & (1<<pageBits - 1)
	word, bit := &page[offset/64], uint64(1)<<(offset%64)
	was := *word&bit != 0
	if on {
		*word |= bit
	} else {
		*word &^= bit
	}
	return was
}

// count is how many pairs are members.
func (s *numberSet) count() int64 {
	n := int64(len(s.other))
	for _, pages := range s.pages {
		for _, page := range pages {
			for _, word := range page {
				n += int64(bits.OnesCount64(word))
			}
		}
	}
	return n
}

// sendLedger is every message a carrier was sent, keyed by what Relay puts
// on the wire to identify it: the carrier template (one per campaign or
// tenant here) and the number. Neither carrier takes a Relay message id on
// a send, so this pair is the only identity the carrier can see.
type sendLedger struct {
	mu         sync.Mutex
	sent       numberSet
	duplicates atomic.Int64
	samples    []string
}

// mark records one send, and counts it when the pair was sent before.
func (l *sendLedger) mark(template, msisdn string) (first bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.sent.swap(template, msisdn, true) {
		return true
	}
	l.duplicates.Add(1)
	if len(l.samples) < 5 {
		l.samples = append(l.samples, template+" "+msisdn)
	}
	return false
}

func (l *sendLedger) duplicateSamples() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.samples...)
}

// rcsTotals is Relay's view of a run, summed over its campaigns (or, for API
// sends, its messages): delivered includes read; failed is every message
// refunded after a hold (refused by the carrier, undelivered, expired);
// rejected is refused at the gate, never held.
type rcsTotals struct {
	recipients, delivered, failed, rejected, unsettled int64
}

// verdict collects PASS and FAIL lines.
type verdict struct {
	lines []string
	fails []string
}

func (v *verdict) check(ok bool, format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	if ok {
		v.lines = append(v.lines, "PASS "+line)
		return
	}
	v.lines = append(v.lines, "FAIL "+line)
	v.fails = append(v.fails, "FAIL "+line)
}

func (v *verdict) note(format string, args ...any) {
	v.lines = append(v.lines, "NOTE "+fmt.Sprintf(format, args...))
}

// printChecks prints a run's check lines last, where they are read.
func printChecks(lines []string) {
	if len(lines) == 0 {
		return
	}
	fmt.Println("\nstrict checks:")
	failed := 0
	for _, line := range lines {
		fmt.Println("  " + line)
		if strings.HasPrefix(line, "FAIL") {
			failed++
		}
	}
	if failed == 0 {
		fmt.Println("  => ALL PASS")
	} else {
		fmt.Printf("  => %d FAILED\n", failed)
	}
}

// strictRCS checks a finished RCS run. fake is the carrier's bookkeeping, at
// the Airtel fake when Airtel ran (nil otherwise); charged is the tenants'
// wallets' net movement over the run; apiErrors is the API's log summary.
func strictRCS(ctx context.Context, admin *pgxpool.Pool, ch clickhouse, fake *trustsignal, at *airtel,
	relay rcsTotals, tenants []string, charged int64, apiErrors map[string]int) *verdict {

	v := &verdict{}
	price := pricePerMessage("RCS")
	accepted, refused, undelivered := fake.accepted.Load(), fake.refused.Load(), fake.undelivered.Load()

	// The carrier's books.
	v.check(fake.ledger.duplicates.Load() == 0, "no message sent twice: %d duplicate sends of one (template, number) %v",
		fake.ledger.duplicates.Load(), fake.ledger.duplicateSamples())
	v.check(fake.badRequests.Load() == 0, "carrier saw no malformed or unauthorised request: %d bad", fake.badRequests.Load())
	if at != nil {
		if reasons := at.invalidReasons(); len(reasons) > 0 {
			v.note("airtel refused as malformed: %v", reasons)
		}
		counters := at.counters()
		v.note("airtel 429s %d (by customer id %v), Relay retries after a 429 %d", counters["throttled429"],
			at.throttledByCustomer(), counters["retriedAfter429"])
		v.check(counters["throttledNeverRetried"] == 0,
			"every message answered 429 was sent again: %d never were", counters["throttledNeverRetried"])
		v.check(counters["capabilityCalls"] == 0, "no capability calls for a text template: %d", counters["capabilityCalls"])
	}

	// Relay's books against the carrier's.
	v.check(relay.rejected == 0, "no message refused at the gate: %d rejected", relay.rejected)
	v.check(relay.unsettled == 0, "every message settled: %d still queued or sent", relay.unsettled)
	v.check(relay.delivered+relay.failed+relay.rejected == relay.recipients,
		"delivered %d + failed %d + rejected %d == recipients %d", relay.delivered, relay.failed, relay.rejected, relay.recipients)
	v.check(relay.delivered+relay.failed == accepted+refused,
		"delivered + failed (refunded) %d == sent to the carrier %d (accepted %d + refused %d)",
		relay.delivered+relay.failed, accepted+refused, accepted, refused)
	v.check(relay.delivered == accepted-undelivered, "delivered %d == carrier accepted %d - reported failed %d",
		relay.delivered, accepted, undelivered)

	// Every message settled exactly once: one terminal transition each in
	// the event log. A read is its own event (detail 'read') and moves no
	// count, so it is left out.
	tenantIDs := tenantFilter(tenants)
	if tenantIDs != "" {
		out, err := ch.query(`SELECT count() FROM message_events` + tenantIDs +
			` AND to_state IN ('delivered','undelivered','expired','carrier_rejected') AND detail != 'read' FORMAT TSV`)
		events, _ := strconv.ParseInt(strings.TrimSpace(out), 10, 64)
		switch {
		case err != nil:
			v.check(false, "settlement events readable: %v", err)
		case events == 0 && relay.delivered+relay.failed > 0:
			v.note("message_events holds no terminal events for this run: settled-once is unchecked")
		default:
			v.check(events == relay.delivered+relay.failed,
				"every message settled exactly once: %d terminal events for %d settled messages", events,
				relay.delivered+relay.failed)
		}
	}

	// The wallet, to the paisa.
	v.check(charged == relay.delivered*price, "wallets charged %d paise == delivered %d x %d", charged, relay.delivered, price)
	if len(tenants) > 0 {
		var charges, refunds int64
		err := admin.QueryRow(ctx, `SELECT
			coalesce(sum(amount_minor) FILTER (WHERE entry_type = 'charge'), 0),
			coalesce(sum(amount_minor) FILTER (WHERE entry_type = 'refund'), 0)
			FROM wallet_ledger WHERE tenant_id::text = ANY($1)`, tenants).Scan(&charges, &refunds)
		if err != nil {
			v.check(false, "wallet ledger readable: %v", err)
		} else {
			v.check(refunds == relay.failed*price, "refunds %d paise == failed %d x %d", refunds, relay.failed, price)
			v.check(charges == (relay.delivered+relay.failed)*price, "holds %d paise == (delivered + failed) %d x %d",
				charges, relay.delivered+relay.failed, price)
		}
	}

	// Receipts.
	v.check(fake.hook.failed.Load() == 0, "no webhook given up after %d attempts: %d gave up",
		webhookAttempts, fake.hook.failed.Load())
	v.note("webhooks posted %d (reads %d), retried %d, errors %v", fake.hook.posted.Load(), fake.hook.reads.Load(),
		fake.hook.retries.Load(), fake.hook.summary()["errors"])
	unmatched := 0
	for line, n := range apiErrors {
		if strings.Contains(line, "did not send") {
			unmatched += n
		}
	}
	v.check(unmatched == 0, "every receipt matched a message Relay sent: %d unmatched", unmatched)
	return v
}

// campaignTotals sums campaign counts into Relay's totals.
func campaignTotals(counts []campaignCounts) rcsTotals {
	var t rcsTotals
	for _, c := range counts {
		t.recipients += int64(c.Recipients)
		t.delivered += int64(c.Delivered + c.Read)
		t.failed += int64(c.Failed)
		t.rejected += int64(c.Rejected)
		t.unsettled += int64(c.Queued + c.Sent)
	}
	return t
}

// campaignCounts is the part of a campaign's poll the checks read.
type campaignCounts struct {
	Recipients                                      int
	Queued, Sent, Delivered, Failed, Rejected, Read int
}

// messageTotals is Relay's totals for messages outside campaigns (API
// sends), from the warehouse.
func messageTotals(ch clickhouse, tenants []string) (rcsTotals, error) {
	var t rcsTotals
	out, err := ch.query(`SELECT status, count() FROM messages FINAL` + tenantFilter(tenants) + ` GROUP BY status FORMAT TSV`)
	if err != nil {
		return t, err
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		status, count, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		n, _ := strconv.ParseInt(count, 10, 64)
		t.recipients += n
		switch status {
		case "delivered":
			t.delivered += n
		case "undelivered", "carrier_rejected", "expired":
			t.failed += n
		case "rejected":
			t.rejected += n
		default:
			t.unsettled += n
		}
	}
	return t, nil
}
