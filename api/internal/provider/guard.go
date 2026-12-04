package provider

import (
	"context"
	"errors"
	"math/rand"
	"sync"
	"time"
)

// Policy controls timeouts, retries and the circuit breaker for one upstream.
type Policy struct {
	Timeout       time.Duration // per attempt
	MaxAttempts   int           // including the first call
	BaseBackoff   time.Duration
	MaxBackoff    time.Duration
	FailureThresh int           // consecutive transient failures before the breaker opens
	OpenFor       time.Duration // how long the breaker stays open
}

// DefaultPolicy matches docs/ARCHITECTURE.md failure handling.
func DefaultPolicy(timeout time.Duration) Policy {
	return Policy{
		Timeout:       timeout,
		MaxAttempts:   3,
		BaseBackoff:   200 * time.Millisecond,
		MaxBackoff:    2 * time.Second,
		FailureThresh: 5,
		OpenFor:       30 * time.Second,
	}
}

// Guard wraps calls to one upstream provider.
type Guard struct {
	Name   string
	policy Policy
	rnd    *rand.Rand
	now    func() time.Time
	mu     sync.Mutex
	fails  int
	openAt time.Time // zero when closed
	probe  bool      // true while a half-open trial call is in flight
	sleep  func(context.Context, time.Duration) error
	// Observe is called once per Do with the op and outcome (ok, transient, permanent, breaker).
	Observe func(provider, op, outcome string, d time.Duration)
}

// NewGuard builds a Guard. Tests can replace now and sleep via options in the test package.
func NewGuard(name string, p Policy) *Guard {
	return &Guard{
		Name:   name,
		policy: p,
		rnd:    rand.New(rand.NewSource(time.Now().UnixNano())), // #nosec G404 -- jitter, not security
		now:    time.Now,
		sleep:  sleepCtx,
	}
}

// backoff returns the full-jitter delay before attempt n (n >= 1).
func (g *Guard) backoff(n int) time.Duration {
	d := g.policy.BaseBackoff << (n - 1)
	if d > g.policy.MaxBackoff || d <= 0 {
		d = g.policy.MaxBackoff
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return time.Duration(g.rnd.Int63n(int64(d) + 1))
}

// allow reports whether a call may proceed and whether it is the half-open probe.
func (g *Guard) allow() (bool, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.openAt.IsZero() {
		return true, false
	}
	if g.now().Sub(g.openAt) < g.policy.OpenFor {
		return false, false
	}
	if g.probe {
		return false, false
	}
	g.probe = true
	return true, true
}

func (g *Guard) record(success bool, probe bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if probe {
		g.probe = false
	}
	if success {
		g.fails = 0
		g.openAt = time.Time{}
		return
	}
	g.fails++
	if probe || g.fails >= g.policy.FailureThresh {
		g.openAt = g.now()
	}
}

// Do runs fn with the policy. Transient errors are retried with jittered backoff.
func Do[T any](ctx context.Context, g *Guard, op string, fn func(context.Context) (T, error)) (T, error) {
	var zero T
	start := g.now()
	ok, probe := g.allow()
	if !ok {
		g.observe(op, "breaker", start)
		return zero, ErrBreakerOpen
	}

	var lastErr error
	for attempt := 1; attempt <= g.policy.MaxAttempts; attempt++ {
		if attempt > 1 {
			if err := g.sleep(ctx, g.backoff(attempt-1)); err != nil {
				break
			}
		}
		actx, cancel := context.WithTimeout(ctx, g.policy.Timeout)
		v, err := fn(actx)
		cancel()
		if err == nil {
			g.record(true, probe)
			g.observe(op, "ok", start)
			return v, nil
		}
		lastErr = err
		if !errors.Is(err, ErrTransient) || ctx.Err() != nil {
			break
		}
	}

	if ctx.Err() != nil {
		// The caller gave up. That says nothing about the provider's health.
		g.record(true, probe)
		g.observe(op, "canceled", start)
		return zero, ctx.Err()
	}
	if errors.Is(lastErr, ErrTransient) || errors.Is(lastErr, context.DeadlineExceeded) {
		g.record(false, probe)
		g.observe(op, "transient", start)
	} else {
		// A permanent error means the upstream answered; it is not an outage.
		g.record(true, probe)
		g.observe(op, "permanent", start)
	}
	return zero, lastErr
}

func (g *Guard) observe(op, outcome string, start time.Time) {
	if g.Observe != nil {
		g.Observe(g.Name, op, outcome, g.now().Sub(start))
	}
}

// Open reports whether the breaker is currently open (for readiness and tests).
func (g *Guard) Open() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return !g.openAt.IsZero() && g.now().Sub(g.openAt) < g.policy.OpenFor
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
