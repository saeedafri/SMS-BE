package api

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// The abuse guard and the send-rate check, decision by decision, against a
// counted Redis: the same answers as before the round trips were collapsed,
// and one round trip each where there used to be three.

var guardClock = time.Date(2026, 12, 22, 10, 30, 15, 0, time.UTC)

func limiterServer(rdb *redis.Client, limits AbuseLimits) *Server {
	return &Server{
		Redis:  rdb,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Abuse:  limits,
		Now:    func() time.Time { return guardClock },
	}
}

func guardHit(s *Server, ip, path, token string) *httptest.ResponseRecorder {
	guarded := s.abuseGuard(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.RemoteAddr = ip + ":1234"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	guarded.ServeHTTP(rec, req)
	return rec
}

func guardMinute() string { return strconv.FormatInt(guardClock.Unix()/60, 10) }

func tokenWindowKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return abuseKey("token", fmt.Sprintf("%x:%s", sum[:12], guardMinute()))
}

func ipWindowKey(ip string) string { return abuseKey("ip", ip+":"+guardMinute()) }

func wantCode(t *testing.T, rec *httptest.ResponseRecorder, want int, what string) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("%s = %d %s, want %d", what, rec.Code, rec.Body, want)
	}
}

func retryAfterOf(t *testing.T, rec *httptest.ResponseRecorder) time.Duration {
	t.Helper()
	seconds, err := strconv.Atoi(rec.Header().Get("Retry-After"))
	if err != nil {
		t.Fatalf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}
	return time.Duration(seconds) * time.Second
}

func exists(t *testing.T, rdb *redis.Client, key string) bool {
	t.Helper()
	n, err := rdb.Exists(context.Background(), key).Result()
	if err != nil {
		t.Fatal(err)
	}
	return n == 1
}

func TestAbuseGuardDecisions(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name   string
		limits AbuseLimits
		free   bool // must cost no Redis round trip at all
		run    func(t *testing.T, s *Server, ip, session, key string)
	}{
		{"under the address limit", AbuseLimits{PerIPMinute: 3}, false, func(t *testing.T, s *Server, ip, _, _ string) {
			for i := 0; i < 3; i++ {
				wantCode(t, guardHit(s, ip, "/v1/me", ""), http.StatusOK, fmt.Sprintf("request %d", i+1))
			}
		}},
		{"over the address limit bans for the first rung", AbuseLimits{PerIPMinute: 3}, false, func(t *testing.T, s *Server, ip, _, _ string) {
			for i := 0; i < 3; i++ {
				guardHit(s, ip, "/v1/me", "")
			}
			rec := guardHit(s, ip, "/v1/me", "")
			wantCode(t, rec, http.StatusTooManyRequests, "4th request")
			if wait := retryAfterOf(t, rec); wait < 14*time.Minute || wait > 15*time.Minute {
				t.Errorf("first ban = %s, want 15 minutes", wait)
			}
			if !exists(t, s.Redis, abuseKey("ban", ip)) {
				t.Error("no ban recorded")
			}
		}},
		{"a banned address is refused and not counted", AbuseLimits{PerIPMinute: 3, PerTokenMinute: 5}, false, func(t *testing.T, s *Server, ip, session, _ string) {
			s.Redis.Set(ctx, abuseKey("ban", ip), 1, time.Hour)
			rec := guardHit(s, ip, "/v1/auth/login", session)
			wantCode(t, rec, http.StatusTooManyRequests, "banned address")
			if wait := retryAfterOf(t, rec); wait < 59*time.Minute {
				t.Errorf("Retry-After %s, want the ban's remaining hour", wait)
			}
			if exists(t, s.Redis, ipWindowKey(ip)) || exists(t, s.Redis, tokenWindowKey(session)) {
				t.Error("a refused banned request was counted in a window")
			}
		}},
		{"an API key is not counted against its address", AbuseLimits{PerIPMinute: 2}, false, func(t *testing.T, s *Server, ip, _, key string) {
			for i := 0; i < 6; i++ {
				wantCode(t, guardHit(s, ip, "/v1/messages", key), http.StatusOK, fmt.Sprintf("key request %d", i+1))
			}
			if exists(t, s.Redis, ipWindowKey(ip)) {
				t.Error("an API-key request was counted against its address")
			}
		}},
		{"an API key from a banned address is refused", AbuseLimits{PerIPMinute: 2}, false, func(t *testing.T, s *Server, ip, _, key string) {
			s.Redis.Set(ctx, abuseKey("ban", ip), 1, 15*time.Minute)
			wantCode(t, guardHit(s, ip, "/v1/messages", key), http.StatusTooManyRequests, "key from banned address")
		}},
		{"a session over its limit is refused, never banned", AbuseLimits{PerTokenMinute: 2}, false, func(t *testing.T, s *Server, ip, session, _ string) {
			guardHit(s, ip, "/v1/me", session)
			guardHit(s, randomTestIP(), "/v1/me", session)
			rec := guardHit(s, randomTestIP(), "/v1/me", session)
			wantCode(t, rec, http.StatusTooManyRequests, "3rd request on one session")
			if wait := retryAfterOf(t, rec); wait < time.Second || wait > time.Minute {
				t.Errorf("Retry-After %s, want the rest of the minute", wait)
			}
			wantCode(t, guardHit(s, ip, "/v1/me", "sess_other_"+randomTestID()), http.StatusOK, "another session, same address")
			if exists(t, s.Redis, abuseKey("ban", ip)) {
				t.Error("a credential's burst banned an address")
			}
		}},
		{"an API key uses the per-key limit", AbuseLimits{PerTokenMinute: 100, PerKeyMinute: 2}, false, func(t *testing.T, s *Server, ip, _, key string) {
			guardHit(s, ip, "/v1/messages", key)
			guardHit(s, ip, "/v1/messages", key)
			wantCode(t, guardHit(s, ip, "/v1/messages", key), http.StatusTooManyRequests, "3rd request on one key")
		}},
		{"an address over its limit does not count the credential", AbuseLimits{PerIPMinute: 1, PerTokenMinute: 5}, false, func(t *testing.T, s *Server, ip, session, _ string) {
			wantCode(t, guardHit(s, ip, "/v1/me", session), http.StatusOK, "1st request")
			wantCode(t, guardHit(s, ip, "/v1/me", session), http.StatusTooManyRequests, "2nd request")
			if n, _ := s.Redis.Incr(ctx, tokenWindowKey(session)).Result(); n != 2 {
				t.Errorf("session window holds %d after the refused request, want 1", n-1)
			}
		}},
		{"carrier webhooks, health and ignored networks cost no round trip", AbuseLimits{PerIPMinute: 1, PerTokenMinute: 1}, true, func(t *testing.T, s *Server, ip, session, _ string) {
			_, office, _ := net.ParseCIDR("198.51.100.0/24")
			s.Abuse.Ignore = []*net.IPNet{office}
			for i := 0; i < 3; i++ {
				wantCode(t, guardHit(s, ip, "/v1/carrier-webhooks/rcs/airtel/tok", ""), http.StatusOK, "carrier webhook")
				wantCode(t, guardHit(s, ip, "/healthz", ""), http.StatusOK, "healthz")
				wantCode(t, guardHit(s, "198.51.100.7", "/v1/me", session), http.StatusOK, "ignored network")
			}
		}},
		{"no limits configured costs no round trip", AbuseLimits{}, true, func(t *testing.T, s *Server, ip, session, _ string) {
			wantCode(t, guardHit(s, ip, "/v1/me", session), http.StatusOK, "unlimited")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lr := newLimiterRedis(t)
			s := limiterServer(lr.client, tc.limits)
			before := lr.trips.Load()
			tc.run(t, s, randomTestIP(), "sess_"+randomTestID(), "sk_live_"+randomTestID())
			if tc.free {
				if got := lr.trips.Load() - before; got != 0 {
					t.Errorf("%d Redis round trips, want none", got)
				}
			}
		})
	}
}

// Redis being down fails open: a limiter that takes the API down with it is
// the attack succeeding.
func TestLimitersFailOpenWhenRedisIsDown(t *testing.T) {
	lr := downRedis(t)
	s := limiterServer(lr.client, AbuseLimits{PerIPMinute: 1, PerTokenMinute: 1, PerKeyMinute: 1})
	s.SendRatePerSecond = 1
	ip := randomTestIP()
	for i := 0; i < 3; i++ {
		wantCode(t, guardHit(s, ip, "/v1/me", "sess_x"), http.StatusOK, "session request, Redis down")
		wantCode(t, guardHit(s, ip, "/v1/messages", "sk_live_x"), http.StatusOK, "key request, Redis down")
		wantCode(t, guardHit(s, ip, "/v1/me", ""), http.StatusOK, "anonymous request, Redis down")
		if !s.allowSend(context.Background(), uuid.New(), "live") {
			t.Fatal("allowSend refused with Redis down")
		}
	}
}

func TestAllowSendDecisions(t *testing.T) {
	ctx := context.Background()
	t.Run("live budget", func(t *testing.T) {
		lr := newLimiterRedis(t)
		s := limiterServer(lr.client, AbuseLimits{})
		s.SendRatePerSecond = 3
		tenant := uuid.New()
		for i := 0; i < 3; i++ {
			if !s.allowSend(ctx, tenant, "live") {
				t.Fatalf("send %d inside the budget refused", i+1)
			}
		}
		if s.allowSend(ctx, tenant, "live") {
			t.Fatal("4th send in the window allowed")
		}
		if !s.allowSend(ctx, tenant, "test") || !s.allowSend(ctx, uuid.New(), "live") {
			t.Fatal("another environment or tenant shared the budget")
		}
		ttl, err := s.Redis.PTTL(ctx, fmt.Sprintf("relay:sendrate:%s:live", tenant)).Result()
		if err != nil || ttl <= 0 || ttl > sendRateWindow {
			t.Fatalf("window TTL = %s (%v), want (0, %s]", ttl, err, sendRateWindow)
		}
	})
	t.Run("test keys keep the small budget", func(t *testing.T) {
		lr := newLimiterRedis(t)
		s := limiterServer(lr.client, AbuseLimits{})
		s.SendRatePerSecond = 25_000
		tenant := uuid.New()
		for i := 0; i < testBurst; i++ {
			if !s.allowSend(ctx, tenant, "test") {
				t.Fatalf("test send %d refused", i+1)
			}
		}
		if s.allowSend(ctx, tenant, "test") {
			t.Fatal("test send over the burst allowed")
		}
	})
	t.Run("no budget costs no round trip", func(t *testing.T) {
		lr := newLimiterRedis(t)
		s := limiterServer(lr.client, AbuseLimits{})
		if !s.allowSend(ctx, uuid.New(), "live") || lr.trips.Load() != 0 {
			t.Fatalf("unlimited send: %d round trips", lr.trips.Load())
		}
	})
}

// One round trip per request: the guard's ban check and both windows, and
// the send-rate check, each in one EVALSHA. Before: three for a session (ban
// PTTL, address window, credential window), two for a key, and the send-rate
// check two on the first send of each window.
func TestOneRedisRoundTripPerCheck(t *testing.T) {
	lr := newLimiterRedis(t)
	s := limiterServer(lr.client, AbuseLimits{PerIPMinute: 1 << 30, PerTokenMinute: 1 << 30, PerKeyMinute: 1 << 30})
	s.SendRatePerSecond = 1 << 30
	lr.client.Ping(context.Background()) // warm the connection outside the count
	measure := func(what string, do func()) {
		t.Helper()
		before := lr.trips.Load()
		do()
		if got := lr.trips.Load() - before; got != 1 {
			t.Errorf("%s: %d Redis round trips, want 1", what, got)
		}
	}
	ip := randomTestIP()
	measure("session request", func() { guardHit(s, ip, "/v1/me", "sess_"+randomTestID()) })
	measure("API-key request", func() { guardHit(s, ip, "/v1/messages", "sk_live_"+randomTestID()) })
	measure("anonymous request", func() { guardHit(s, ip, "/v1/me", "") })
	tenant := uuid.New()
	measure("first send of a window", func() { s.allowSend(context.Background(), tenant, "live") })
	measure("next send", func() { s.allowSend(context.Background(), tenant, "live") })
}

// go test -run '^$' -bench RedisTrips ./internal/api/ — reports Redis round
// trips per API send (guard + send-rate check).
func BenchmarkRedisTripsPerAPISend(b *testing.B) {
	lr := newLimiterRedis(b)
	s := limiterServer(lr.client, AbuseLimits{PerIPMinute: 1 << 30, PerKeyMinute: 1 << 30})
	s.SendRatePerSecond = 1 << 30
	tenant, ip, key := uuid.New(), randomTestIP(), "sk_live_"+randomTestID()
	lr.client.Ping(context.Background())
	lr.trips.Store(0)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		guardHit(s, ip, "/v1/messages", key)
		s.allowSend(context.Background(), tenant, "live")
	}
	b.ReportMetric(float64(lr.trips.Load())/float64(b.N), "redis-trips/send")
}
