// Command refbench measures candidate stores for the delivery-receipt lookup:
// the operator's message id in a receipt, back to the message it names.
//
//	go run ./cmd/loadtest/refbench --store rocks --preload 20000000 --rate 7600 --duration 3m
//
// It writes `rate` references a second in batches every 250ms and, alongside,
// looks up the batch written two seconds earlier (a receipt's usual delay)
// plus a tenth as many older ones (late receipts). It runs against the local
// stack only (deploy/local/test.env) and drops what it made.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"math/big"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"bufio"
	"net/url"
	"os"
)

type ref struct {
	key             string
	tenant, message uuid.UUID
	created         time.Time
}

type store interface {
	setup(ctx context.Context) error
	write(ctx context.Context, refs []ref) error
	lookup(ctx context.Context, keys []string) (int, error)
	size(ctx context.Context) string
	drop(ctx context.Context) error
}

func main() {
	kind := flag.String("store", "rocks", "rocks | mergetree | postgres | redis")
	preload := flag.Int("preload", 0, "references written before the timed run, as fast as the store takes them")
	rate := flag.Int("rate", 7600, "references written (and looked up) a second")
	duration := flag.Duration("duration", 3*time.Minute, "timed run")
	flag.Parse()

	env := readEnv("deploy/local/test.env")
	ctx := context.Background()
	var s store
	container := ""
	switch *kind {
	case "rocks", "mergetree":
		conn, err := clickhouseConn(env["CLICKHOUSE_URL"])
		if err != nil {
			log.Fatal(err)
		}
		s, container = &chStore{conn: conn, rocks: *kind == "rocks"}, "relay-local-clickhouse"
	case "postgres":
		pool, err := pgxpool.New(ctx, env["DATABASE_ADMIN_URL"])
		if err != nil {
			log.Fatal(err)
		}
		s, container = &pgStore{pool: pool}, "relay-local-postgres"
	case "redis":
		opts, err := redis.ParseURL(env["REDIS_URL"])
		if err != nil {
			log.Fatal(err)
		}
		s, container = &redisStore{client: redis.NewClient(opts)}, "relay-local-redis"
	default:
		log.Fatalf("unknown store %q", *kind)
	}
	if err := s.setup(ctx); err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := s.drop(ctx); err != nil {
			log.Print("drop: ", err)
		}
	}()

	var all []string
	if *preload > 0 {
		start := time.Now()
		for done := 0; done < *preload; {
			batch := make([]ref, min(50_000, *preload-done))
			for i := range batch {
				batch[i] = newRef()
			}
			if err := s.write(ctx, batch); err != nil {
				log.Fatal(err)
			}
			for _, r := range batch[:len(batch)/100] {
				all = append(all, r.key) // a sample to draw late receipts from
			}
			done += len(batch)
		}
		fmt.Printf("preload %d in %.1fs (%.0f/s) size %s\n", *preload, time.Since(start).Seconds(),
			float64(*preload)/time.Since(start).Seconds(), s.size(ctx))
	}

	stats := sampleContainer(container)
	per := *rate / 4
	var history [][]string
	var writeTimes, lookupTimes []time.Duration
	missing, looked := 0, 0
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	end := time.Now().Add(*duration)
	for time.Now().Before(end) {
		<-tick.C
		batch := make([]ref, per)
		keys := make([]string, per)
		for i := range batch {
			batch[i] = newRef()
			keys[i] = batch[i].key
		}
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			t := time.Now()
			if err := s.write(ctx, batch); err != nil {
				log.Fatal(err)
			}
			writeTimes = append(writeTimes, time.Since(t))
		}()
		if len(history) >= 8 { // two seconds ago
			want := append([]string{}, history[len(history)-8]...)
			seen := map[string]bool{}
			for _, k := range want {
				seen[k] = true
			}
			for i := 0; i < per/10 && len(all) > 0; i++ {
				if k := all[randomInt(len(all))]; !seen[k] {
					seen[k] = true
					want = append(want, k)
				}
			}
			t := time.Now()
			found, err := s.lookup(ctx, want)
			if err != nil {
				log.Fatal(err)
			}
			lookupTimes = append(lookupTimes, time.Since(t))
			missing += len(want) - found
			looked += len(want)
		}
		wg.Wait()
		history = append(history, keys)
		all = append(all, keys[:len(keys)/10]...)
	}
	cpu, mem := stats.stop()
	fmt.Printf("store=%s rate=%d/s for %s: write p50 %s p99 %s | lookup(%d keys) p50 %s p99 %s | missing %d of %d\n",
		*kind, *rate, *duration, pct(writeTimes, 50), pct(writeTimes, 99), per+per/10,
		pct(lookupTimes, 50), pct(lookupTimes, 99), missing, looked)
	fmt.Printf("%s cpu avg %.0f%% peak %.0f%%, mem peak %.0f MiB, size %s\n", container, cpu.avg(), cpu.peak(), mem.peak(), s.size(ctx))
}

func newRef() ref {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return ref{key: "LOADTEST:" + hex.EncodeToString(b), tenant: uuid.New(), message: uuid.New(),
		created: time.Now().UTC()}
}

func randomInt(n int) int {
	v, _ := rand.Int(rand.Reader, big.NewInt(int64(n)))
	return int(v.Int64())
}

func pct(values []time.Duration, p int) time.Duration {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]time.Duration{}, values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	return sorted[(len(sorted)-1)*p/100].Round(100 * time.Microsecond)
}

// ClickHouse: EmbeddedRocksDB (a key-value table with a TTL) or a MergeTree
// sorted by the reference.
type chStore struct {
	conn  driver.Conn
	rocks bool
}

func (c *chStore) setup(ctx context.Context) error {
	ddl := `CREATE TABLE bench_refs (key String, tenant UUID, message UUID, created DateTime64(3))
		ENGINE = EmbeddedRocksDB(259200) PRIMARY KEY key`
	if !c.rocks {
		ddl = `CREATE TABLE bench_refs (key String, tenant UUID, message UUID, created DateTime64(3))
			ENGINE = MergeTree ORDER BY key SETTINGS index_granularity = 256`
	}
	_ = c.conn.Exec(ctx, `DROP TABLE IF EXISTS bench_refs`)
	return c.conn.Exec(ctx, ddl)
}

func (c *chStore) write(ctx context.Context, refs []ref) error {
	batch, err := c.conn.PrepareBatch(ctx, `INSERT INTO bench_refs (key, tenant, message, created)`)
	if err != nil {
		return err
	}
	for _, r := range refs {
		if err := batch.Append(r.key, r.tenant, r.message, r.created); err != nil {
			return err
		}
	}
	return batch.Send()
}

func (c *chStore) lookup(ctx context.Context, keys []string) (int, error) {
	rows, err := c.conn.Query(ctx, `SELECT key, tenant, message, created FROM bench_refs WHERE key IN ('`+
		strings.Join(keys, "','")+`')`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	found := 0
	for rows.Next() {
		found++
	}
	return found, rows.Err()
}

func (c *chStore) size(ctx context.Context) string {
	var bytes uint64
	_ = c.conn.QueryRow(ctx, `SELECT sum(total_bytes) FROM system.tables WHERE name = 'bench_refs' AND database = currentDatabase()`).Scan(&bytes)
	if c.rocks {
		out, _ := exec.Command("docker", "exec", "relay-local-clickhouse", "sh", "-c",
			"du -sh /var/lib/clickhouse/store/*/*/rocksdb 2>/dev/null | tail -1").Output()
		return strings.TrimSpace(string(out))
	}
	return fmt.Sprintf("%.0f MiB", float64(bytes)/(1<<20))
}

func (c *chStore) drop(ctx context.Context) error {
	return c.conn.Exec(ctx, `DROP TABLE IF EXISTS bench_refs SYNC`)
}

// Postgres: one table, the reference its primary key.
type pgStore struct{ pool *pgxpool.Pool }

func (p *pgStore) setup(ctx context.Context) error {
	_, err := p.pool.Exec(ctx, `DROP TABLE IF EXISTS bench_refs;
		CREATE TABLE bench_refs (key text PRIMARY KEY, tenant uuid NOT NULL, message uuid NOT NULL, created timestamptz NOT NULL)`)
	return err
}

func (p *pgStore) write(ctx context.Context, refs []ref) error {
	_, err := p.pool.CopyFrom(ctx, pgx.Identifier{"bench_refs"}, []string{"key", "tenant", "message", "created"},
		pgx.CopyFromSlice(len(refs), func(i int) ([]any, error) {
			return []any{refs[i].key, refs[i].tenant, refs[i].message, refs[i].created}, nil
		}))
	return err
}

func (p *pgStore) lookup(ctx context.Context, keys []string) (int, error) {
	rows, err := p.pool.Query(ctx, `SELECT key, tenant, message, created FROM bench_refs WHERE key = ANY($1)`, keys)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	found := 0
	for rows.Next() {
		found++
	}
	return found, rows.Err()
}

func (p *pgStore) size(ctx context.Context) string {
	var size string
	_ = p.pool.QueryRow(ctx, `SELECT pg_size_pretty(pg_total_relation_size('bench_refs'))`).Scan(&size)
	return size
}

func (p *pgStore) drop(ctx context.Context) error {
	_, err := p.pool.Exec(ctx, `DROP TABLE IF EXISTS bench_refs`)
	return err
}

// Redis: one key per reference with a three-day expiry.
type redisStore struct{ client *redis.Client }

func (r *redisStore) setup(ctx context.Context) error { return nil }

func (r *redisStore) write(ctx context.Context, refs []ref) error {
	pipe := r.client.Pipeline()
	for _, x := range refs {
		pipe.Set(ctx, "bench:"+x.key, x.tenant.String()+x.message.String()+x.created.Format(time.RFC3339Nano), 72*time.Hour)
	}
	_, err := pipe.Exec(ctx)
	return err
}

func (r *redisStore) lookup(ctx context.Context, keys []string) (int, error) {
	prefixed := make([]string, len(keys))
	for i, k := range keys {
		prefixed[i] = "bench:" + k
	}
	values, err := r.client.MGet(ctx, prefixed...).Result()
	found := 0
	for _, v := range values {
		if v != nil {
			found++
		}
	}
	return found, err
}

func (r *redisStore) size(ctx context.Context) string {
	info, _ := r.client.Info(ctx, "memory").Result()
	for _, line := range strings.Split(info, "\n") {
		if strings.HasPrefix(line, "used_memory_human:") {
			keys, _ := r.client.DBSize(ctx).Result()
			return strings.TrimSpace(strings.TrimPrefix(line, "used_memory_human:")) + fmt.Sprintf(" for %d keys", keys)
		}
	}
	return "?"
}

func (r *redisStore) drop(ctx context.Context) error {
	iter := r.client.Scan(ctx, 0, "bench:*", 10_000).Iterator()
	var batch []string
	for iter.Next(ctx) {
		batch = append(batch, iter.Val())
		if len(batch) == 10_000 {
			r.client.Unlink(ctx, batch...)
			batch = batch[:0]
		}
	}
	if len(batch) > 0 {
		r.client.Unlink(ctx, batch...)
	}
	return iter.Err()
}

func clickhouseConn(raw string) (driver.Conn, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	password, _ := u.User.Password()
	return clickhouse.Open(&clickhouse.Options{Addr: []string{u.Hostname() + ":9000"},
		Auth: clickhouse.Auth{Database: strings.TrimPrefix(u.Path, "/"), Username: u.User.Username(), Password: password}})
}

func readEnv(path string) map[string]string {
	file, err := os.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()
	env := map[string]string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if key, value, ok := strings.Cut(scanner.Text(), "="); ok {
			env[key] = value
		}
	}
	for _, key := range []string{"CLICKHOUSE_URL", "DATABASE_ADMIN_URL", "REDIS_URL"} {
		u, err := url.Parse(env[key])
		if err != nil || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost") {
			log.Fatalf("refusing: %s is not on this machine", key)
		}
	}
	return env
}

type series []float64

func (s series) avg() float64 {
	total := 0.0
	for _, v := range s {
		total += v
	}
	return total / float64(max(len(s), 1))
}

func (s series) peak() float64 {
	best := 0.0
	for _, v := range s {
		best = max(best, v)
	}
	return best
}

type sampler struct {
	cpu, mem series
	done     chan struct{}
	wg       sync.WaitGroup
}

func sampleContainer(name string) *sampler {
	s := &sampler{done: make(chan struct{})}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			out, err := exec.Command("docker", "stats", "--no-stream", "--format", "{{.CPUPerc}} {{.MemUsage}}", name).Output()
			if err == nil {
				var cpu, mem float64
				var unit string
				fmt.Sscanf(strings.ReplaceAll(string(out), "%", ""), "%f %f%s", &cpu, &mem, &unit)
				if strings.HasPrefix(unit, "GiB") {
					mem *= 1024
				}
				s.cpu, s.mem = append(s.cpu, cpu), append(s.mem, mem)
			}
			select {
			case <-s.done:
				return
			case <-time.After(2 * time.Second):
			}
		}
	}()
	return s
}

func (s *sampler) stop() (series, series) {
	close(s.done)
	s.wg.Wait()
	return s.cpu, s.mem
}
