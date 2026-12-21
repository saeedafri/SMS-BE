// Command outcome-bench measures the compact outcome store: it writes one
// realistic day of message outcomes into a scratch ClickHouse database through
// both adapters (sorted column, Roaring bitmaps), merges, measures bytes per
// message, proves a retried or repeated batch leaves no duplicates, and prints
// megabytes per day at 4 to 400 crore messages.
//
//	go run ./cmd/outcome-bench --n 10000000
//
// It uses CLICKHOUSE_URL's host and credentials (deploy/local/test.env) but only
// the database it creates (--db, default lab_outcomes), which it drops at the
// end unless --keep.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"log"
	"math"
	"math/rand/v2"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"github.com/saeedafri/sms-be/internal/outcomes"
	"github.com/saeedafri/sms-be/internal/store"
)

func main() {
	n := flag.Int("n", 10_000_000, "messages in the simulated day")
	db := flag.String("db", "lab_outcomes", "scratch database (created and dropped)")
	envFile := flag.String("env", "deploy/local/test.env", "file with CLICKHOUSE_URL")
	keep := flag.Bool("keep", false, "keep the scratch database")
	seed := flag.Uint64("seed", 20261220, "random seed")
	flag.Parse()
	if *db == "sms" || *db == "sms_test" {
		log.Fatal("refusing to write into a real database")
	}

	raw := os.Getenv("CLICKHOUSE_URL")
	if raw == "" {
		raw = readEnv(*envFile)["CLICKHOUSE_URL"]
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		log.Fatalf("CLICKHOUSE_URL: %v", err)
	}
	if h := u.Hostname(); h != "127.0.0.1" && h != "localhost" {
		log.Fatalf("refusing to run against %s: local stack only", h)
	}
	ctx := context.Background()
	u.Path = "/default"
	admin, err := store.OpenClickHouse(ctx, u.String())
	if err != nil {
		log.Fatal(err)
	}
	must(admin.Exec(ctx, "CREATE DATABASE IF NOT EXISTS "+*db))
	u.Path = "/" + *db
	conn, err := store.OpenClickHouse(ctx, u.String())
	if err != nil {
		log.Fatal(err)
	}
	if !*keep {
		defer func() { _ = admin.Exec(ctx, "DROP DATABASE IF EXISTS "+*db) }()
	}

	must(conn.Exec(ctx, outcomes.ColumnDDL("outcome_col", 90, 730)))
	for _, ddl := range outcomes.BitmapDDL("outcome_bm") {
		must(conn.Exec(ctx, ddl))
	}
	col := &outcomes.ColumnStore{Conn: conn, Table: "outcome_col"}
	bm := &outcomes.BitmapStore{Conn: conn, Table: "outcome_bm"}

	reasons, _ := outcomes.NewReasons(nil)
	rng := rand.New(rand.NewPCG(*seed, *seed^0x9e3779b97f4a7c15))
	day := uint16(time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC).Unix() / 86400)

	start := time.Now()
	var batch []outcomes.Record
	var first []outcomes.Record
	sends, written, batchNo := 0, 0, 0
	counts := map[outcomes.Status]int{}
	flush := func() {
		if len(batch) == 0 {
			return
		}
		batchNo++
		id := fmt.Sprintf("bench-%d", batchNo)
		if err := col.Write(ctx, id, batch); err != nil {
			log.Fatal(err)
		}
		if err := bm.Write(ctx, id, batch); err != nil {
			log.Fatal(err)
		}
		if first == nil {
			first = append([]outcomes.Record(nil), batch...)
		}
		batch = batch[:0]
	}
	for written < *n {
		sends++
		size := campaignSize(rng)
		if size > *n-written {
			size = *n - written
		}
		for seq := 0; seq < size; seq++ {
			status, reason := outcome(rng, reasons)
			o, _ := outcomes.Pack(status, reason)
			counts[status]++
			batch = append(batch, outcomes.Record{
				Key:            outcomes.Key{Send: uint64(sends), Seq: uint32(seq)},
				Day:            day,
				Outcome:        o,
				DeliveryMinute: deliveryMinute(rng, status),
			})
			if len(batch) == 200_000 {
				flush()
			}
		}
		written += size
	}
	flush()
	insertTook := time.Since(start)

	// No duplicates: the same batch again under the same token is dropped by
	// the server, and the same messages under a new token replace themselves.
	before := count(ctx, conn, "SELECT count() FROM outcome_col FINAL")
	if err := col.Write(ctx, "bench-1", first); err != nil {
		log.Fatal(err)
	}
	if err := col.Write(ctx, "bench-1-again-new-token", first); err != nil {
		log.Fatal(err)
	}
	if err := bm.Write(ctx, "bench-1-again-new-token", first); err != nil {
		log.Fatal(err)
	}
	for _, t := range []string{"outcome_col", "outcome_bm"} {
		must(conn.Exec(ctx, "OPTIMIZE TABLE "+t+" FINAL"))
	}
	after := count(ctx, conn, "SELECT count() FROM outcome_col")
	bmTotal := count(ctx, conn, "SELECT sum(c) FROM (SELECT groupBitmapMerge(seqs) AS c FROM outcome_bm GROUP BY send, outcome)")

	// Lookups through both adapters agree.
	probe := []outcomes.Key{first[0].Key, first[len(first)/2].Key, first[len(first)-1].Key}
	gotCol, err := col.Lookup(ctx, probe)
	if err != nil {
		log.Fatal(err)
	}
	gotBm, err := bm.Lookup(ctx, probe)
	if err != nil {
		log.Fatal(err)
	}
	agree := true
	for _, k := range probe {
		if gotCol[k].Outcome != gotBm[k].Outcome {
			agree = false
		}
	}

	// Exceptions only: the same column table holding just the messages that
	// were not delivered; "delivered" is then a finished send's missing rows.
	must(conn.Exec(ctx, strings.Replace(outcomes.ColumnDDL("outcome_exc", 90, 730), "delivery_minute UInt16", "delivery_minute_unused UInt16", 1)))
	delivered, _ := outcomes.Pack(outcomes.Delivered, 0)
	must(conn.Exec(ctx, fmt.Sprintf("INSERT INTO outcome_exc (send, seq, day, outcome) SELECT send, seq, day, outcome FROM outcome_col FINAL WHERE outcome != %d", delivered)))
	must(conn.Exec(ctx, "OPTIMIZE TABLE outcome_exc FINAL"))

	colBytes := columnBytes(ctx, conn, "outcome_col")
	bmBytes := partBytes(ctx, conn, "outcome_bm")
	excBytes := partBytes(ctx, conn, "outcome_exc")
	total := float64(*n)
	colTotal := partBytes(ctx, conn, "outcome_col")
	withMinute := float64(colTotal)
	outcomeOnly := withMinute - float64(colBytes["delivery_minute"])
	floor := entropyBits(ctx, conn, "outcome") / 8 * total
	minuteFloor := entropyBits(ctx, conn, "delivery_minute") / 8 * total

	fmt.Printf("\nSimulated day: %d messages in %d sends (%d distinct failure codes), inserted in %s\n",
		*n, sends, len(reasons.Codes()), insertTook.Round(time.Millisecond))
	fmt.Printf("outcomes: delivered %.2f%%  undelivered %.2f%%  expired %.2f%%  rejected %.2f%%  refused %.2f%%\n",
		pct(counts[outcomes.Delivered], *n), pct(counts[outcomes.Undelivered], *n), pct(counts[outcomes.Expired], *n),
		pct(counts[outcomes.Rejected], *n), pct(counts[outcomes.Refused], *n))
	fmt.Printf("no duplicates: rows before retry %d, after same-token retry + new-token repeat + merge %d; bitmap members %d; lookups agree %v\n",
		before, after, bmTotal, agree)
	fmt.Println("\ncolumn store bytes per column:")
	for _, c := range []string{"send", "seq", "day", "outcome", "delivery_minute"} {
		fmt.Printf("  %-16s %12d bytes  %8.4f bytes/msg\n", c, colBytes[c], float64(colBytes[c])/total)
	}
	fmt.Println()
	type design struct {
		name  string
		bytes float64
	}
	designs := []design{
		{"floor: outcome entropy", floor},
		{"exceptions only: outcome", float64(excBytes)},
		{"column: outcome only", outcomeOnly},
		{"column: outcome + delivery minute", withMinute},
		{"bitmaps: outcome only", float64(bmBytes)},
		{"floor: delivery-minute entropy", minuteFloor},
	}
	fmt.Printf("%-36s %10s %10s %10s %10s %10s %10s %10s\n", "design", "B/msg", "4 cr", "10 cr", "100 cr", "200 cr", "300 cr", "400 cr")
	for _, d := range designs {
		per := d.bytes / total
		fmt.Printf("%-36s %10.4f", d.name, per)
		for _, crore := range []float64{4, 10, 100, 200, 300, 400} {
			fmt.Printf(" %8.1fMB", per*crore*1e7/1e6)
		}
		fmt.Println()
	}
	fmt.Println("(MB = 10^6 bytes per day; 1 crore = 10^7 messages)")
}

// campaignSize draws from a log-normal: most sends are a few thousand, a few
// reach lakhs.
func campaignSize(rng *rand.Rand) int {
	return max(1, int(math.Exp(8+1.6*rng.NormFloat64())))
}

var failureCodes = func() []string {
	var c []string
	for i := 1; i <= 30; i++ {
		c = append(c, fmt.Sprintf("smpp_receipt:UNDELIV:%03d", i))
	}
	return c
}()

// outcome draws a realistic status: 90% delivered, 6% undelivered across 30
// codes (Zipf: a few codes dominate), 2.5% expired, 1% rejected, 0.5% refused.
func outcome(rng *rand.Rand, reasons *outcomes.Reasons) (outcomes.Status, uint16) {
	p := rng.Float64()
	switch {
	case p < 0.90:
		return outcomes.Delivered, 0
	case p < 0.96:
		i := int(math.Min(float64(len(failureCodes)-1), math.Floor(math.Pow(rng.Float64(), 2.5)*float64(len(failureCodes)))))
		id, _ := reasons.ID(failureCodes[i])
		return outcomes.Undelivered, id
	case p < 0.985:
		return outcomes.Expired, 0
	case p < 0.995:
		id, _ := reasons.ID(fmt.Sprintf("smpp_submit:0x%08X", 0x58+rng.IntN(4)))
		return outcomes.Rejected, id
	default:
		id, _ := reasons.ID("gate:dnd")
		return outcomes.Refused, id
	}
}

// deliveryMinute: 75% within a minute, 15% in 2-5, 8% in 6-60, 2% later.
func deliveryMinute(rng *rand.Rand, status outcomes.Status) uint16 {
	if status != outcomes.Delivered && status != outcomes.Undelivered {
		return 0
	}
	p := rng.Float64()
	switch {
	case p < 0.75:
		return 1
	case p < 0.90:
		return uint16(2 + rng.IntN(4))
	case p < 0.98:
		return uint16(6 + rng.IntN(55))
	default:
		return uint16(61 + rng.IntN(1380))
	}
}

func columnBytes(ctx context.Context, conn driver.Conn, table string) map[string]uint64 {
	rows, err := conn.Query(ctx, "SELECT name, data_compressed_bytes FROM system.columns WHERE database = currentDatabase() AND table = ?", table)
	if err != nil {
		log.Fatal(err)
	}
	defer rows.Close()
	out := map[string]uint64{}
	for rows.Next() {
		var name string
		var b uint64
		if err := rows.Scan(&name, &b); err != nil {
			log.Fatal(err)
		}
		out[name] = b
	}
	return out
}

// partBytes is a table's compressed size from its parts; system.columns
// reports zero for compact parts.
func partBytes(ctx context.Context, conn driver.Conn, table string) uint64 {
	return count(ctx, conn, "SELECT sum(data_compressed_bytes) FROM system.parts WHERE active AND database = currentDatabase() AND table = '"+table+"'")
}

// entropyBits is the Shannon entropy per message of a column of outcome_col:
// no lossless encoding of these values can average fewer bits.
func entropyBits(ctx context.Context, conn driver.Conn, column string) float64 {
	var h float64
	if err := conn.QueryRow(ctx, "SELECT -sum(p * log2(p)) FROM (SELECT count() / (SELECT count() FROM outcome_col FINAL) AS p FROM outcome_col FINAL GROUP BY "+column+")").Scan(&h); err != nil {
		log.Fatal(err)
	}
	return h
}

func count(ctx context.Context, conn driver.Conn, q string) uint64 {
	var v uint64
	if err := conn.QueryRow(ctx, q).Scan(&v); err != nil {
		log.Fatalf("%s: %v", q, err)
	}
	return v
}

func pct(a, b int) float64 { return 100 * float64(a) / float64(b) }

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func readEnv(path string) map[string]string {
	out := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		if k, v, ok := strings.Cut(strings.TrimSpace(s.Text()), "="); ok && !strings.HasPrefix(k, "#") {
			out[k] = v
		}
	}
	return out
}
