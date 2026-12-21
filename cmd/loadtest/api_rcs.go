package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var apiConcurrency = flag.Int("api-concurrency", 512, "api-sends (rcs): requests in flight at once; the pace is --api-rate unless this many cannot keep up")

// measureRCSAPISends sends --api-sends RCS messages through POST /v1/messages
// with live API keys (scope send:rcs), one tenant after another, at --api-rate
// from a fixed pool of workers: a goroutine per tick would pile up unbounded
// the moment the API slows, and measure the pile instead of the API. Then it
// waits for every message to settle and runs the same strict checks as a
// campaign, plus the API's own: every request answered, and every answer a
// message Relay holds.
func measureRCSAPISends(ctx context.Context, admin *pgxpool.Pool, ch clickhouse, ts []tenant, before []int64,
	side carrierSide, rcs *trustsignal, o options) (map[string]any, *verdict) {

	at, _ := side.(*airtel)
	if at != nil {
		at.secMu.Lock()
		at.arrivals = map[string]int64{}
		at.secMu.Unlock()
	}
	workers := max(*apiConcurrency, 1)
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns, transport.MaxIdleConnsPerHost = workers, workers
	httpClient := &http.Client{Timeout: 60 * time.Second, Transport: transport}

	// A live key per tenant, as an integration sends: a dashboard session
	// takes a different, uncached path that no high-volume sender uses.
	senders := make([]client, len(ts))
	tenantIDs := make([]string, len(ts))
	for i, t := range ts {
		var key struct {
			Secret string `json:"secret"`
		}
		if err := t.api.call("POST", "/v1/developer/api-keys", map[string]any{
			"name": "loadtest", "environment": "live", "scopes": []string{"send:rcs"}}, &key); err != nil {
			log.Fatalf("api key: %v", err)
		}
		senders[i] = client{base: t.api.base, token: key.Secret, http: httpClient}
		tenantIDs[i] = t.ID
	}

	type sent struct {
		start  int64 // unix nanos
		took   time.Duration
		status string
		id     string
	}
	total := *apiSends
	results := make([]sent, total)
	var pace *pacer
	if *apiRate > 0 {
		pace = &pacer{every: time.Second / time.Duration(*apiRate)}
	}
	var next, done atomic.Int64
	var wg sync.WaitGroup
	began := time.Now()
	progress, stopProgress := context.WithCancel(ctx)
	go func() {
		tick := time.NewTicker(5 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-progress.Done():
				return
			case <-tick.C:
				fmt.Printf("%6.0fs api sends answered %d/%d | %s\n", time.Since(began).Seconds(), done.Load(), total, side.line())
			}
		}
	}()
	for range min(workers, total) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(next.Add(1) - 1)
				if i >= total {
					return
				}
				if pace != nil {
					pace.wait()
				}
				t := ts[i%len(ts)]
				start := time.Now()
				status, id := postMessage(senders[i%len(ts)], map[string]any{
					"senderId": t.Sender, "templateId": t.Template, "to": apiNumber(i),
					"body":      "Hi Asha, your order has shipped and arrives tomorrow.",
					"variables": map[string]string{"firstName": "Asha"},
				})
				results[i] = sent{start: start.UnixNano(), took: time.Since(start), status: status, id: id}
				done.Add(1)
			}
		}()
	}
	wg.Wait()
	sendSeconds := time.Since(began).Seconds()

	statuses := map[string]int{}
	ids := map[string]bool{}
	answers := make([]float64, 0, total)
	accepted := 0
	for _, s := range results {
		statuses[s.status]++
		answers = append(answers, ms(s.took))
		if strings.HasPrefix(s.status, "2") && !strings.Contains(s.status, "rejected") {
			accepted++
			ids[s.id] = true
		}
	}
	log.Printf("API sends: %d in %.1fs (%.0f/s, asked %d/s); statuses %v; waiting for settlement",
		total, sendSeconds, float64(total)/sendSeconds, *apiRate, statuses)

	// Settled when the warehouse holds no message still queued or sent and
	// the carrier owes no webhook; stalled when nothing moved for two minutes.
	var totals rcsTotals
	var err error
	deadline := time.Now().Add(o.timeout)
	lastSettled, lastChange := int64(-1), time.Now()
	for {
		totals, err = messageTotals(ch, tenantIDs)
		settled := totals.delivered + totals.failed + totals.rejected
		if err == nil && totals.unsettled == 0 && totals.recipients >= int64(accepted) && side.drained() {
			break
		}
		if settled != lastSettled {
			lastSettled, lastChange = settled, time.Now()
		}
		if time.Now().After(deadline) || (side.drained() && time.Since(lastChange) > 2*time.Minute) {
			break
		}
		fmt.Printf("%6.0fs settling: %+v | %s\n", time.Since(began).Seconds(), totals, side.line())
		time.Sleep(5 * time.Second)
	}
	stopProgress()

	var charged int64
	for i, t := range ts {
		charged += before[i] - balance(t.api)
	}
	v := strictRCS(ctx, admin, ch, rcs, at, totals, tenantIDs, charged, apiErrors(began))
	if err != nil {
		v.check(false, "message totals readable: %v", err)
	}
	v.check(accepted == total, "every API send accepted: %d of %d (%v)", accepted, total, statuses)
	v.check(len(ids) == accepted, "every accepted send has its own message id: %d ids for %d", len(ids), accepted)
	v.check(totals.recipients-totals.rejected == int64(accepted),
		"Relay holds exactly the accepted sends: %d messages for %d accepted", totals.recipients-totals.rejected, accepted)

	out := map[string]any{"sends": total, "askedPerSecond": *apiRate, "concurrency": workers,
		"sendSeconds": math.Round(sendSeconds*10) / 10, "achievedPerSecond": math.Round(float64(total) / sendSeconds),
		"statuses": statuses, "httpMs": quantiles(answers)}
	if at != nil {
		var wire []float64
		at.secMu.Lock()
		for i, s := range results {
			if arrived, ok := at.arrivals[apiNumber(i)]; ok {
				wire = append(wire, float64(arrived-s.start)/1e6)
			}
		}
		at.secMu.Unlock()
		out["toCarrierMs"], out["reachedCarrier"] = quantiles(wire), len(wire)
	}
	log.Printf("API sends: http %v; request->carrier %v", out["httpMs"], out["toCarrierMs"])
	return out, v
}

// postMessage sends one message and names the answer by HTTP status and the
// result's own status, e.g. "201 queued", "422 validation_failed" or
// "error <transport>".
func postMessage(c client, body map[string]any) (status, id string) {
	raw, _ := json.Marshal(body)
	req, err := http.NewRequest("POST", c.base+"/v1/messages", bytes.NewReader(raw))
	if err != nil {
		return "error " + err.Error(), ""
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("authorization", "Bearer "+c.token)
	res, err := c.http.Do(req)
	if err != nil {
		reason := err.Error()
		return "error " + reason[:min(len(reason), 80)], ""
	}
	defer res.Body.Close()
	answer, _ := io.ReadAll(res.Body)
	var reply struct {
		ID        *string `json:"id"`
		Status    string  `json:"status"`
		ErrorCode *string `json:"errorCode"`
		Error     *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(answer, &reply)
	status = fmt.Sprintf("%d %s", res.StatusCode, reply.Status)
	if reply.ErrorCode != nil {
		status += " " + *reply.ErrorCode
	}
	if reply.Error != nil {
		status += " " + reply.Error.Code
	}
	if reply.ID != nil {
		id = *reply.ID
	}
	return strings.TrimSpace(status), id
}
