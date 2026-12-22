package api

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// limiterRedis is the Redis the limiter tests run against: the real one when
// REDIS_URL is set (make test, on the server), otherwise an in-process fake.
// Either way every round trip is counted, which is what the round-trip tests
// and benchmarks measure: one Process call or one pipeline is one trip.
//
// The fake is a go-redis hook that answers the handful of commands the
// limiters send without ever dialling, so it needs no server, no port and no
// new module. Lua cannot run here, so scripts are answered by Go mirrors
// registered against the script's SHA (fakeScripts); the real-Redis run is
// what holds the Lua itself to the same table.
type limiterRedis struct {
	client *redis.Client
	trips  atomic.Int64
	fake   *fakeRedis // nil against real Redis
}

func newLimiterRedis(t testing.TB) *limiterRedis {
	t.Helper()
	lr := &limiterRedis{}
	if url := os.Getenv("REDIS_URL"); url != "" {
		opts, err := redis.ParseURL(url)
		if err != nil {
			t.Fatal(err)
		}
		lr.client = redis.NewClient(opts)
		if err := lr.client.Ping(context.Background()).Err(); err != nil {
			t.Fatalf("REDIS_URL set but unreachable: %v", err)
		}
		lr.client.AddHook(tripCounter{&lr.trips})
	} else {
		lr.fake = newFakeRedis()
		// Never dialled: the fake hook answers before the connection layer.
		lr.client = redis.NewClient(&redis.Options{Addr: "fake.invalid:0", MaxRetries: -1})
		lr.client.AddHook(tripCounter{&lr.trips})
		lr.client.AddHook(lr.fake)
	}
	t.Cleanup(func() { _ = lr.client.Close() })
	return lr
}

// downRedis is a client whose server is gone: a port that refuses at once.
func downRedis(t testing.TB) *limiterRedis {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	_ = listener.Close()
	lr := &limiterRedis{client: redis.NewClient(&redis.Options{
		Addr: addr, MaxRetries: -1, DialTimeout: 200 * time.Millisecond,
		DialerRetries: 1, DialerRetryTimeout: time.Millisecond,
	})}
	lr.client.AddHook(tripCounter{&lr.trips})
	t.Cleanup(func() { _ = lr.client.Close() })
	return lr
}

type tripCounter struct{ n *atomic.Int64 }

func (tripCounter) DialHook(next redis.DialHook) redis.DialHook { return next }
func (c tripCounter) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		c.n.Add(1)
		return next(ctx, cmd)
	}
}
func (c tripCounter) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) error {
		c.n.Add(1)
		return next(ctx, cmds)
	}
}

// fakeRedis keeps integer values and their TTLs. TTLs are recorded, not
// counted down: no test here outlives a window.
type fakeRedis struct {
	mu   sync.Mutex
	vals map[string]int64
	ttls map[string]time.Duration
}

func newFakeRedis() *fakeRedis {
	return &fakeRedis{vals: map[string]int64{}, ttls: map[string]time.Duration{}}
}

func (*fakeRedis) DialHook(next redis.DialHook) redis.DialHook { return next }
func (f *fakeRedis) ProcessHook(redis.ProcessHook) redis.ProcessHook {
	return func(_ context.Context, cmd redis.Cmder) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.exec(cmd)
		return cmd.Err()
	}
}
func (f *fakeRedis) ProcessPipelineHook(redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(_ context.Context, cmds []redis.Cmder) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		var first error
		for _, cmd := range cmds {
			f.exec(cmd)
			if err := cmd.Err(); err != nil && first == nil {
				first = err
			}
		}
		return first
	}
}

func (f *fakeRedis) incr(key string) int64 { f.vals[key]++; return f.vals[key] }
func (f *fakeRedis) expire(key string, ttl time.Duration) bool {
	if _, ok := f.vals[key]; !ok {
		return false
	}
	f.ttls[key] = ttl
	return true
}

// pttl answers as Redis does: -2 no key, -1 no expiry, else milliseconds.
func (f *fakeRedis) pttl(key string) int64 {
	if _, ok := f.vals[key]; !ok {
		return -2
	}
	ttl, ok := f.ttls[key]
	if !ok {
		return -1
	}
	return ttl.Milliseconds()
}

func (f *fakeRedis) del(key string) int64 {
	if _, ok := f.vals[key]; !ok {
		return 0
	}
	delete(f.vals, key)
	delete(f.ttls, key)
	return 1
}

func (f *fakeRedis) exec(cmd redis.Cmder) {
	args := make([]string, len(cmd.Args()))
	for i, a := range cmd.Args() {
		args[i] = fmt.Sprint(a)
	}
	num := func(i int) int64 { n, _ := strconv.ParseInt(args[i], 10, 64); return n }
	switch strings.ToLower(args[0]) {
	case "ping":
		cmd.(*redis.StatusCmd).SetVal("PONG")
	case "incr":
		cmd.(*redis.IntCmd).SetVal(f.incr(args[1]))
	case "expire":
		cmd.(*redis.BoolCmd).SetVal(f.expire(args[1], time.Duration(num(2))*time.Second))
	case "pexpire":
		cmd.(*redis.BoolCmd).SetVal(f.expire(args[1], time.Duration(num(2))*time.Millisecond))
	case "pttl":
		ms := f.pttl(args[1])
		if ms < 0 {
			cmd.(*redis.DurationCmd).SetVal(time.Duration(ms))
		} else {
			cmd.(*redis.DurationCmd).SetVal(time.Duration(ms) * time.Millisecond)
		}
	case "set": // SET key value [EX s | PX ms]
		f.vals[args[1]] = num(2)
		delete(f.ttls, args[1])
		for i := 3; i+1 < len(args); i += 2 {
			switch strings.ToLower(args[i]) {
			case "ex":
				f.ttls[args[1]] = time.Duration(num(i+1)) * time.Second
			case "px":
				f.ttls[args[1]] = time.Duration(num(i+1)) * time.Millisecond
			}
		}
		cmd.(*redis.StatusCmd).SetVal("OK")
	case "exists":
		var n int64
		for _, key := range args[1:] {
			if _, ok := f.vals[key]; ok {
				n++
			}
		}
		cmd.(*redis.IntCmd).SetVal(n)
	case "del":
		var n int64
		for _, key := range args[1:] {
			n += f.del(key)
		}
		cmd.(*redis.IntCmd).SetVal(n)
	case "evalsha", "eval":
		sha := args[1]
		if strings.ToLower(args[0]) == "eval" {
			sha = redis.NewScript(args[1]).Hash()
		}
		script, ok := fakeScripts()[sha]
		if !ok {
			cmd.SetErr(fmt.Errorf("NOSCRIPT fake has no mirror for %s", sha))
			return
		}
		numKeys := int(num(2))
		keys, argv := args[3:3+numKeys], args[3+numKeys:]
		cmd.(*redis.Cmd).SetVal(script(f, keys, argv))
	default:
		cmd.SetErr(fmt.Errorf("fake redis: %s not supported", args[0]))
	}
}

func randomTestIP() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	// 10/8, so a test never collides with a real caller in a shared Redis.
	return fmt.Sprintf("10.%d.%d.%d", b[1], b[2], 1+b[3]%250)
}

func randomTestID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return strconv.FormatUint(binary.BigEndian.Uint64(b[:]), 36)
}
