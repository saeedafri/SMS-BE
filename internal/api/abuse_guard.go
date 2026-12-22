package api

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// AbuseLimits bound how hard one caller may hit the API, on every route.
//
// PerIPMinute is requests per caller address per minute; going over bans the
// address, for longer each time it comes back. PerTokenMinute is requests per
// session per minute and PerKeyMinute per API key, refused but never banned,
// because a credential is one customer and a ban would be an outage we chose
// for them. Zero turns a limit off. Ignore lists networks that are never
// limited: the office, a monitoring service.
//
// A request carrying an API key is not counted against its address: one
// customer's servers sending a hundred thousand messages a minute from one
// address is the product working, and their send rate is governed per tenant
// (SEND_RATE_PER_SECOND). A key that does not authenticate is counted, so
// guessing or flooding with made-up keys is still banned.
type AbuseLimits struct {
	PerIPMinute    int
	PerTokenMinute int
	PerKeyMinute   int
	Ignore         []*net.IPNet
}

// banLadder is how long each successive ban lasts within a day.
var banLadder = []time.Duration{15 * time.Minute, time.Hour, 4 * time.Hour, 24 * time.Hour}

const strikeMemory = 24 * time.Hour

func abuseKey(kind, value string) string { return "relay:abuse:" + kind + ":" + value }

// abuseGuard enforces AbuseLimits. It runs after trustedProxyRealIP, so the
// address it counts is the real caller's — the dashboard user's own address
// once the BFF proves it — and never the proxy's.
//
// Carrier webhooks and /healthz are exempt: an operator delivering a burst of
// receipts is the system working. Redis being down fails open, logged: a
// limiter that takes the API down with it is the attack succeeding.
func (s *Server) abuseGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limits := s.Abuse
		if s.Redis == nil || (limits.PerIPMinute <= 0 && limits.PerTokenMinute <= 0 && limits.PerKeyMinute <= 0) ||
			r.URL.Path == "/healthz" || strings.HasPrefix(r.URL.Path, "/v1/carrier-webhooks/") {
			next.ServeHTTP(w, r)
			return
		}
		ctx := r.Context()
		ip := clientIP(r)
		if parsed := net.ParseIP(ip); parsed != nil && inAny(limits.Ignore, parsed) {
			next.ServeHTTP(w, r)
			return
		}
		minute := strconv.FormatInt(s.now().Unix()/60, 10)
		token := credentialOf(r)
		apiKey := isAPIKey(token)

		// What this request is checked against. The ban applies whenever the
		// per-address limit is on; the address window counts only requests
		// without an API key; the credential window counts whatever it carries.
		checkBan := limits.PerIPMinute > 0
		ipLimit := 0
		if checkBan && !apiKey {
			ipLimit = limits.PerIPMinute
		}
		tokenLimit := limits.PerTokenMinute
		if apiKey {
			tokenLimit = limits.PerKeyMinute
		}
		if tokenLimit <= 0 || token == "" {
			tokenLimit = 0
		}
		if !checkBan && tokenLimit == 0 {
			next.ServeHTTP(w, r)
			return
		}
		tokenKey := ""
		if tokenLimit > 0 {
			sum := sha256.Sum256([]byte(token))
			tokenKey = abuseKey("token", fmt.Sprintf("%x:%s", sum[:12], minute))
		}

		verdict, err := s.abuseCheck(ctx, ip, minute, checkBan, ipLimit, tokenKey)
		if err != nil {
			// Logged only where the address window was being counted, as it
			// always was: a key-only request during an outage would otherwise
			// log once per send.
			if ipLimit > 0 {
				s.Logger.Warn("abuse guard skipped: redis", "error", err)
			}
			next.ServeHTTP(w, r)
			return
		}
		if verdict.banned > 0 {
			refuseAbuse(w, verdict.banned)
			return
		}
		if ipLimit > 0 && verdict.ipCount > int64(ipLimit) {
			refuseAbuse(w, s.ban(ctx, ip, verdict.ipCount))
			return
		}
		if tokenLimit > 0 && verdict.tokenCount > int64(tokenLimit) {
			refuseAbuse(w, time.Duration(60-s.now().Unix()%60)*time.Second)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// abuseScript is abuseGuard's whole conversation with Redis in one round trip.
// It used to be three per request — the ban's PTTL, then the address window,
// then the credential window — on every API call, and at 7,500 sends a second
// those trips were 7.7% of the API's CPU and had 124 goroutines queued for a
// pool connection (profile, 22 Dec 2026).
//
// A script rather than a pipeline because the steps are conditional and the
// order is the rule: a banned address is refused without being counted in
// either window, and a request that crosses the address limit is refused
// without being counted against its credential. A pipeline would count both,
// which re-bans an address the minute its ban lifts.
//
// KEYS: ban, address window, credential window.
// ARGV: check the ban (1/0), the address limit (0: not counted), count the
// credential (1/0), window TTL in seconds.
// Returns {ban PTTL in ms (<= 0: none), address count, credential count}.
var abuseScript = redis.NewScript(`
local ban = -2
if ARGV[1] == '1' then
  ban = redis.call('PTTL', KEYS[1])
  if ban > 0 then return {ban, 0, 0} end
end
local ip = 0
local limit = tonumber(ARGV[2])
if limit > 0 then
  ip = redis.call('INCR', KEYS[2])
  redis.call('EXPIRE', KEYS[2], ARGV[4])
  if ip > limit then return {ban, ip, 0} end
end
local token = 0
if ARGV[3] == '1' then
  token = redis.call('INCR', KEYS[3])
  redis.call('EXPIRE', KEYS[3], ARGV[4])
end
return {ban, ip, token}
`)

// abuseWindowTTL outlives the minute it counts, so a late request in the
// minute still finds its counter.
const abuseWindowTTL = 2 * time.Minute

type abuseVerdict struct {
	banned     time.Duration
	ipCount    int64
	tokenCount int64
}

func (s *Server) abuseCheck(ctx context.Context, ip, minute string, checkBan bool,
	ipLimit int, tokenKey string) (abuseVerdict, error) {
	flag := func(on bool) string {
		if on {
			return "1"
		}
		return "0"
	}
	// An unused key is still passed, so the script's KEYS are positional.
	keys := []string{abuseKey("ban", ip), abuseKey("ip", ip+":"+minute), tokenKey}
	if tokenKey == "" {
		keys[2] = abuseKey("token", "")
	}
	out, err := abuseScript.Run(ctx, s.Redis, keys, flag(checkBan), ipLimit,
		flag(tokenKey != ""), int(abuseWindowTTL/time.Second)).Int64Slice()
	if err != nil {
		return abuseVerdict{}, err
	}
	if len(out) != 3 {
		return abuseVerdict{}, fmt.Errorf("abuse guard: script returned %d values", len(out))
	}
	var verdict abuseVerdict
	if out[0] > 0 {
		verdict.banned = time.Duration(out[0]) * time.Millisecond
	}
	verdict.ipCount, verdict.tokenCount = out[1], out[2]
	return verdict, nil
}

// countRejectedKey counts a request whose API key did not authenticate
// against its address, as abuseGuard counts a request with no key.
func (s *Server) countRejectedKey(r *http.Request) {
	limits := s.Abuse
	if s.Redis == nil || limits.PerIPMinute <= 0 {
		return
	}
	ip := clientIP(r)
	if parsed := net.ParseIP(ip); parsed != nil && inAny(limits.Ignore, parsed) {
		return
	}
	ctx := r.Context()
	minute := strconv.FormatInt(s.now().Unix()/60, 10)
	if count, err := s.countWindow(ctx, abuseKey("ip", ip+":"+minute)); err == nil &&
		count > int64(limits.PerIPMinute) {
		s.ban(ctx, ip, count)
	}
}

func (s *Server) countWindow(ctx context.Context, key string) (int64, error) {
	pipe := s.Redis.Pipeline()
	incr := pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, abuseWindowTTL)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, err
	}
	return incr.Val(), nil
}

// ban bans ip for the next rung of the ladder and returns how long. Only the
// request that crosses the limit adds a strike; the rest of that burst is
// already refused by the ban.
func (s *Server) ban(ctx context.Context, ip string, count int64) time.Duration {
	strikes, err := s.Redis.Incr(ctx, abuseKey("strikes", ip)).Result()
	if err != nil {
		strikes = 1
	}
	s.Redis.Expire(ctx, abuseKey("strikes", ip), strikeMemory)
	duration := banLadder[min(int(strikes), len(banLadder))-1]
	s.Redis.Set(ctx, abuseKey("ban", ip), strikes, duration)
	s.Logger.Warn("abuse guard: address banned", "ip", ip, "requests_this_minute", count,
		"strike", strikes, "ban", duration.String())
	return duration
}

// credentialOf is the API key or session a request carries, whichever it sends.
func credentialOf(r *http.Request) string {
	if token, ok := bearerToken(r); ok {
		return token
	}
	if cookie, err := r.Cookie("relay_session"); err == nil {
		return cookie.Value
	}
	return ""
}

func refuseAbuse(w http.ResponseWriter, wait time.Duration) {
	seconds := int(wait.Round(time.Second) / time.Second)
	if seconds < 1 {
		seconds = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	writeError(w, http.StatusTooManyRequests, "rate_limited",
		fmt.Sprintf("Too many requests. Try again in %s.", humanWait(wait)))
}

func humanWait(wait time.Duration) string {
	if wait >= time.Hour {
		return fmt.Sprintf("%d hours", int((wait+time.Hour-1)/time.Hour))
	}
	minutes := int((wait + time.Minute - 1) / time.Minute)
	if minutes <= 1 {
		return "a minute"
	}
	return fmt.Sprintf("%d minutes", minutes)
}

// Unban lifts a ban on ip at once and forgets its strikes.
func Unban(ctx context.Context, rdb *redis.Client, ip string) error {
	return rdb.Del(ctx, abuseKey("ban", ip), abuseKey("strikes", ip)).Err()
}

// Bans lists every address banned right now and how long each ban has left.
func Bans(ctx context.Context, rdb *redis.Client) (map[string]time.Duration, error) {
	out := map[string]time.Duration{}
	iter := rdb.Scan(ctx, 0, abuseKey("ban", "*"), 500).Iterator()
	for iter.Next(ctx) {
		key := iter.Val()
		if wait, err := rdb.PTTL(ctx, key).Result(); err == nil && wait > 0 {
			out[strings.TrimPrefix(key, abuseKey("ban", ""))] = wait
		}
	}
	return out, iter.Err()
}
