package api

import (
	"strconv"
	"time"
)

// fakeScripts are Go mirrors of the limiters' Lua scripts, step for step, for
// the in-process fake Redis. Keep them in line with abuseScript and
// sendRateScript; the real-Redis run of the same tests is what checks the Lua.
func fakeScripts() map[string]func(f *fakeRedis, keys, argv []string) any {
	return map[string]func(f *fakeRedis, keys, argv []string) any{
		abuseScript.Hash(): func(f *fakeRedis, keys, argv []string) any {
			ttl, _ := strconv.Atoi(argv[3])
			ban := int64(-2)
			if argv[0] == "1" {
				ban = f.pttl(keys[0])
				if ban > 0 {
					return []any{ban, int64(0), int64(0)}
				}
			}
			ip := int64(0)
			limit, _ := strconv.ParseInt(argv[1], 10, 64)
			if limit > 0 {
				ip = f.incr(keys[1])
				f.expire(keys[1], time.Duration(ttl)*time.Second)
				if ip > limit {
					return []any{ban, ip, int64(0)}
				}
			}
			token := int64(0)
			if argv[2] == "1" {
				token = f.incr(keys[2])
				f.expire(keys[2], time.Duration(ttl)*time.Second)
			}
			return []any{ban, ip, token}
		},
		sendRateScript.Hash(): func(f *fakeRedis, keys, argv []string) any {
			ms, _ := strconv.ParseInt(argv[0], 10, 64)
			used := f.incr(keys[0])
			if used == 1 || f.pttl(keys[0]) == -1 {
				f.expire(keys[0], time.Duration(ms)*time.Millisecond)
			}
			return used
		},
	}
}
