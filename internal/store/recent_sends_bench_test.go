package store

import (
	"fmt"
	"runtime"
	"testing"
	"time"

	"github.com/google/uuid"
)

func benchRecord(i int) MessageRecord {
	campaign, template := uuid.New(), uuid.New()
	name, route, ref, text := "Diwali sale", "route-airtel-1", fmt.Sprint(4_471_902+i),
		fmt.Sprintf("Hi Customer %d, your order has shipped and arrives tomorrow. - ACME", i)
	sent := time.Now().UTC()
	channel := "SMS"
	return MessageRecord{TenantID: uuid.New(), ID: uuid.New(), CampaignID: &campaign,
		CampaignName: &name, Channel: "SMS", Country: "IN", SenderHeader: "ACMEIN",
		TemplateID: &template, Msisdn: fmt.Sprintf("+9198%08d", i), Status: "accepted",
		FraudFlag: "none", Segments: 1, CostMinor: 25, Currency: "INR", RouteID: &route,
		CarrierRef: &ref, Carrier: "AIRTEL", DeliveredChannel: &channel, CreatedAt: sent,
		SentAt: &sent, UpdatedAt: sent, Version: 2, RenderedText: &text}
}

func fullRecentSends(n int) (*RecentSends, []string) {
	recent := NewRecentSends(n)
	keys := make([]string, n)
	const flush = 1000
	for start := 0; start < n; start += flush {
		refs := make([]MessageRef, 0, flush)
		for i := start; i < start+flush && i < n; i++ {
			record := benchRecord(i)
			keys[i] = RefKey("AIRTEL", *record.CarrierRef)
			refs = append(refs, MessageRef{Key: keys[i], TenantID: record.TenantID,
				MessageID: record.ID, CreatedAt: record.CreatedAt, Record: &record})
		}
		recent.landed(nil, refs)
	}
	return recent, keys
}

// BenchmarkRecentSendsGC is one full collection with RecentSends holding its
// production 100,000 accepted messages: the mark work those messages add to
// every GC cycle while the send path runs.
func BenchmarkRecentSendsGC(b *testing.B) {
	recent, _ := fullRecentSends(100_000)
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	b.ResetTimer()
	for range b.N {
		runtime.GC()
	}
	b.StopTimer()
	runtime.ReadMemStats(&after)
	b.ReportMetric(float64(after.HeapAlloc)/(1<<20), "heap-MiB")
	runtime.KeepAlive(recent)
}

// BenchmarkRecentSendsCycle is the per-message work: hold an accepted row,
// then find it when its receipt arrives.
func BenchmarkRecentSendsCycle(b *testing.B) {
	recent, _ := fullRecentSends(100_000)
	records := make([]MessageRecord, 1000)
	refs := make([]MessageRef, 1000)
	for i := range records {
		records[i] = benchRecord(i)
		refs[i] = MessageRef{Key: RefKey("JIO", fmt.Sprint(i)), MessageID: records[i].ID,
			TenantID: records[i].TenantID, Record: &records[i]}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for n := 0; n < b.N; n += len(refs) {
		for i := range refs {
			refs[i].MessageID = uuid.New()
		}
		recent.landed(nil, refs)
		for i := range refs {
			if _, _, ok := recent.Find(refs[i].Key); !ok {
				b.Fatal("miss")
			}
		}
	}
}
