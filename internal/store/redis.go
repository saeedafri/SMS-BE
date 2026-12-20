package store

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

// OpenRedis dials Redis and verifies it answers before returning. Redis holds
// rate-limit buckets, idempotency keys, live counters and abuse throttles —
// hot state, never the source of truth. Losing it degrades the system; it does
// not lose messages.
func OpenRedis(ctx context.Context, raw string) (*redis.Client, error) {
	opts, err := redis.ParseURL(raw)
	if err != nil {
		return nil, fmt.Errorf("store: parse redis url: %w", err)
	}
	// go-redis defaults to 10 connections per CPU: 20 on the 2-vCPU server.
	// Each API send makes 3-4 Redis calls (abuse guard, auth, send rate), and at
	// 7,500 sends a second ~3,900 requests stood waiting for one of those 20
	// connections (goroutine dump, throughput study, 20 Dec 2026). A pool_size
	// in REDIS_URL still wins.
	if opts.PoolSize == 0 {
		opts.PoolSize = 128
	}
	client := redis.NewClient(opts)
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("store: ping redis: %w", err)
	}
	return client, nil
}
