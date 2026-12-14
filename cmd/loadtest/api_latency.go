package main

import (
	"flag"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"
)

var (
	apiSends = flag.Int("api-sends", 0, "instead of a campaign, send this many messages through POST /v1/messages and time each to the operator's wire")
	apiRate  = flag.Int("api-rate", 50, "API sends a second, spread over the tenants")
	apiHold  = flag.Duration("api-hold", 15*time.Second, "after sending, how long the fake operator stays up waiting for every queued answer to arrive (long enough to restart a killed API)")
)

// measureAPILatency sends one message at a time through the public send API at
// a fixed rate and times two things per message: the HTTP answer, and the gap
// from the request leaving here to its submit_sm reaching the fake operator.
// The second is "our side": everything Relay does before the operator has it.
func measureAPILatency(ts []tenant, smsc *operator, total, rate int) map[string]any {
	type sent struct {
		start  time.Time
		took   time.Duration
		status string
		id     string
	}
	// Sent with a live API key, as an integration sends: a dashboard session
	// takes a different, uncached path that no high-volume sender uses.
	senders := make([]client, len(ts))
	for i, t := range ts {
		var key struct {
			Secret string `json:"secret"`
		}
		if err := t.api.call("POST", "/v1/developer/api-keys", map[string]any{
			"name": "loadtest", "environment": "live", "scopes": []string{"send:sms"}}, &key); err != nil {
			log.Fatalf("api key: %v", err)
		}
		senders[i] = t.api
		senders[i].token = key.Secret
	}
	results := make([]sent, total)
	var wg sync.WaitGroup
	ticker := time.NewTicker(time.Second / time.Duration(rate))
	defer ticker.Stop()
	for i := range total {
		<-ticker.C
		t, api := ts[i%len(ts)], senders[i%len(ts)]
		wg.Add(1)
		go func() {
			defer wg.Done()
			var reply struct {
				ID        string `json:"id"`
				Status    string `json:"status"`
				ErrorCode string `json:"errorCode"`
			}
			start := time.Now()
			err := api.call("POST", "/v1/messages", map[string]any{
				"senderId": t.Sender, "templateId": t.Template, "to": apiNumber(i),
				"body":      "Hi Asha, your order has shipped and arrives tomorrow.",
				"variables": map[string]string{"firstName": "Asha"},
			}, &reply)
			status := reply.Status + " " + reply.ErrorCode
			if err != nil {
				status = "error " + err.Error()
			}
			results[i] = sent{start: start, took: time.Since(start), status: strings.TrimSpace(status), id: reply.ID}
		}()
	}
	wg.Wait()

	queued := 0
	for _, r := range results {
		if r.status == "queued" || r.status == "sent" {
			queued++
		}
	}
	deadline := time.Now().Add(*apiHold)
	for time.Now().Before(deadline) && smsc.arrivalCount() < queued {
		time.Sleep(200 * time.Millisecond)
	}
	statuses := map[string]int{}
	var answers, wire []float64
	for i, s := range results {
		statuses[s.status]++
		answers = append(answers, ms(s.took))
		if at, ok := smsc.arrival(strings.TrimPrefix(apiNumber(i), "+")); ok {
			wire = append(wire, ms(at.Sub(s.start)))
		}
	}
	// Every answer, for checking afterwards that nothing answered was lost.
	answered := make([]map[string]string, 0, total)
	for i, s := range results {
		answered = append(answered, map[string]string{"to": apiNumber(i), "id": s.id, "status": s.status})
	}
	// More submits than numbers that arrived is a message sent twice.
	out := map[string]any{"operatorSubmits": smsc.submits.Load(), "operatorNumbers": smsc.arrivalCount(),
		"answered": answered, "sends": total, "ratePerSecond": rate, "statuses": statuses,
		"httpMs": quantiles(answers), "toOperatorMs": quantiles(wire), "reachedOperator": len(wire)}
	log.Printf("API latency: %d sends at %d/s, %d reached the operator; http %v; request->operator %v; %v",
		total, rate, len(wire), out["httpMs"], out["toOperatorMs"], statuses)
	return out
}

func apiNumber(i int) string { return fmt.Sprintf("+9191%08d", i) }

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func quantiles(values []float64) map[string]float64 {
	if len(values) == 0 {
		return nil
	}
	slices.Sort(values)
	at := func(q float64) float64 { return values[min(int(q*float64(len(values))), len(values)-1)] }
	return map[string]float64{"p50": at(0.5), "p90": at(0.9), "p99": at(0.99), "p999": at(0.999), "max": values[len(values)-1]}
}
