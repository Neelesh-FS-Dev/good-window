// Package ratelimit implements fixed-window counters in Redis. It fails open
// when Redis is unavailable, so an outage of the limiter does not take the API down.
package ratelimit

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
)

// Limiter counts events per key in Redis.
type Limiter struct {
	rdb *redis.Client
	now func() time.Time
	log *slog.Logger
}

// New returns a Limiter.
func New(rdb *redis.Client, log *slog.Logger) *Limiter {
	return &Limiter{rdb: rdb, now: time.Now, log: log}
}

// Decision is the outcome of Hit.
type Decision struct {
	Allowed    bool
	Remaining  int
	RetryAfter time.Duration
}

// Hit records one event for key and reports whether it is within limit per window.
// A Redis error returns Allowed=true together with the error, so callers can log it.
func (l *Limiter) Hit(ctx context.Context, key string, limit int, window time.Duration) (Decision, error) {
	now := l.now()
	bucket := now.Unix() / int64(window.Seconds())
	bucketEnd := time.Unix((bucket+1)*int64(window.Seconds()), 0)
	k := fmt.Sprintf("rl:%s:%d", key, bucket)

	var incr *redis.IntCmd
	_, err := l.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		incr = p.Incr(ctx, k)
		p.ExpireNX(ctx, k, window+time.Second)
		return nil
	})
	if err != nil {
		return Decision{Allowed: true}, err
	}
	n := int(incr.Val())
	remaining := limit - n
	if remaining < 0 {
		remaining = 0
	}
	return Decision{
		Allowed:    n <= limit,
		Remaining:  remaining,
		RetryAfter: bucketEnd.Sub(now),
	}, nil
}

// Count returns the current value of a daily or manual counter key (0 if absent).
func (l *Limiter) Count(ctx context.Context, key string) (int, error) {
	n, err := l.rdb.Get(ctx, key).Int()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	return n, err
}

// Add increments a counter key and sets its TTL when it is first created.
func (l *Limiter) Add(ctx context.Context, key string, ttl time.Duration) error {
	_, err := l.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.Incr(ctx, key)
		p.ExpireNX(ctx, key, ttl)
		return nil
	})
	return err
}
