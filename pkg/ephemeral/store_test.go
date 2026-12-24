package ephemeral

import (
	"context"
	"errors"
	"fmt"
	"github.com/redis/go-redis/v9"
	"math"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMemoryAtomicConsumptionAndBounds(t *testing.T) {
	ctx := context.Background()
	store := NewMemory(2)
	if err := store.Set(ctx, "oauth", "secret", time.Minute); err != nil {
		t.Fatal(err)
	}
	var winners atomic.Int32
	var group sync.WaitGroup
	for range 20 {
		group.Go(func() {
			_, err := store.Take(ctx, "oauth")
			if err == nil {
				winners.Add(1)
			} else if !errors.Is(err, ErrMissing) {
				t.Error(err)
			}
		})
	}
	group.Wait()
	if winners.Load() != 1 {
		t.Fatal(winners.Load())
	}
	rules := []Counter{{Key: "ip", Limit: 10, Window: time.Minute}, {Key: "account", Limit: 1, Window: time.Minute}}
	ok, err := store.Allow(ctx, rules)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	ok, err = store.Allow(ctx, rules)
	if err != nil || ok {
		t.Fatal(ok, err)
	}
	if err = store.Set(ctx, "extra", "value", time.Minute); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = store.Take(canceled, "ip"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	store.Close()
	if err = store.Ping(ctx); err == nil {
		t.Fatal("closed store accepted ping")
	}
}

func backendStore(t *testing.T, backend string) (Store, func(string) string) {
	t.Helper()
	prefix := fmt.Sprintf("ephemeral-test:%d:%s:", time.Now().UnixNano(), t.Name())
	key := func(s string) string { return prefix + s }
	if backend == "memory" {
		store := NewMemory(100)
		t.Cleanup(func() { _ = store.Close() })
		return store, key
	}
	addr := os.Getenv("KNOWLEDGE_CORE_REDIS_TEST_ADDR")
	if addr == "" {
		t.Skip("set KNOWLEDGE_CORE_REDIS_TEST_ADDR to a disposable Redis instance")
	}
	client := redis.NewClient(&redis.Options{Addr: addr, ContextTimeoutEnabled: true, MaxRetries: -1})
	store := NewRedis(client)
	t.Cleanup(func() {
		cleanup := redis.NewClient(&redis.Options{Addr: addr, MaxRetries: -1})
		defer cleanup.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		var cursor uint64
		for {
			keys, next, err := cleanup.Scan(ctx, cursor, prefix+"*", 100).Result()
			if err != nil {
				t.Error(err)
				break
			}
			if len(keys) > 0 {
				if err := cleanup.Del(ctx, keys...).Err(); err != nil {
					t.Error(err)
				}
			}
			cursor = next
			if cursor == 0 {
				break
			}
		}
		_ = store.Close()
	})
	return store, key
}

func TestBackendsRejectInvalidInputWithoutConsumingCounters(t *testing.T) {
	for _, backend := range []string{"memory", "redis"} {
		t.Run(backend, func(t *testing.T) {
			store, key := backendStore(t, backend)
			ctx := context.Background()
			for _, ttl := range []time.Duration{0, -time.Second, time.Nanosecond} {
				if err := store.Set(ctx, key("invalid"), "value", ttl); err == nil {
					t.Fatal("invalid TTL accepted", ttl)
				}
			}
			if err := store.Set(ctx, "", "value", time.Second); err == nil {
				t.Fatal("empty key accepted")
			}
			if _, err := store.Take(ctx, ""); err == nil {
				t.Fatal("empty take key accepted")
			}
			rule := Counter{Key: key("duplicate"), Limit: 1, Window: time.Minute}
			if _, err := store.Allow(ctx, []Counter{rule, rule}); err == nil {
				t.Fatal("duplicate counter accepted")
			}
			for _, invalid := range [][]Counter{nil, {{Key: "", Limit: 1, Window: time.Minute}}, {rule, {Key: key("bad"), Limit: 0, Window: time.Minute}}, {rule, {Key: key("bad"), Limit: 1, Window: time.Nanosecond}}} {
				if _, err := store.Allow(ctx, invalid); !errors.Is(err, ErrInvalid) {
					t.Fatal("invalid counter result", err)
				}
			}
			if allowed, err := store.Allow(ctx, []Counter{rule}); err != nil || !allowed {
				t.Fatal("invalid batch consumed a counter", allowed, err)
			}
		})
	}
}

func TestBackendStateExpiryAndNilContext(t *testing.T) {
	for _, backend := range []string{"memory", "redis"} {
		t.Run(backend, func(t *testing.T) {
			store, key := backendStore(t, backend)
			ctx := context.Background()
			if err := store.Set(nil, key("nil"), "value", time.Minute); !errors.Is(err, ErrInvalid) {
				t.Fatal(err)
			}
			if _, err := store.Take(nil, key("nil")); !errors.Is(err, ErrInvalid) {
				t.Fatal(err)
			}
			if _, err := store.Allow(nil, []Counter{{Key: key("nil"), Limit: 1, Window: time.Minute}}); !errors.Is(err, ErrInvalid) {
				t.Fatal(err)
			}
			if err := store.Ping(nil); !errors.Is(err, ErrInvalid) {
				t.Fatal(err)
			}
			if err := store.Set(ctx, key("expiry"), "value", time.Millisecond); err != nil {
				t.Fatal(err)
			}
			// The deadline is intentionally later than the requested TTL; Take itself proves expiration.
			// 期限刻意晚于请求的 TTL；由 Take 的结果证明过期。
			deadline, cancel := context.WithTimeout(ctx, 10*time.Millisecond)
			defer cancel()
			<-deadline.Done()
			if _, err := store.Take(ctx, key("expiry")); !errors.Is(err, ErrMissing) {
				t.Fatal("expired state remained readable", err)
			}
		})
	}
}

func TestBackendsTypeMismatchDoesNotPartiallyConsumeBatch(t *testing.T) {
	for _, backend := range []string{"memory", "redis"} {
		t.Run(backend, func(t *testing.T) {
			store, key := backendStore(t, backend)
			ctx := context.Background()
			if err := store.Set(ctx, key("state"), "oauth-secret", time.Minute); err != nil {
				t.Fatal(err)
			}
			first := Counter{Key: key("first"), Limit: 1, Window: time.Minute}
			if _, err := store.Allow(ctx, []Counter{first, {Key: key("state"), Limit: 1, Window: time.Minute}}); err == nil {
				t.Fatal("state used as counter")
			}
			if allowed, err := store.Allow(ctx, []Counter{first}); err != nil || !allowed {
				t.Fatal("failed batch partially consumed first counter", allowed, err)
			}
			value, err := store.Take(ctx, key("state"))
			if err != nil || value != "oauth-secret" {
				t.Fatal("failed batch changed state", value, err)
			}
		})
	}
}

func TestExpiredEntriesDoNotExhaustCapacity(t *testing.T) {
	store := NewMemory(1)
	store.entries["expired"] = entry{expires: time.Now().Add(-time.Second)}
	if err := store.Set(context.Background(), "new", "value", time.Minute); err != nil {
		t.Fatal(err)
	}
	value, err := store.Take(context.Background(), "new")
	if err != nil || value != "value" {
		t.Fatal(value, err)
	}
}

func TestBackendConsumptionCancellationAndClosure(t *testing.T) {
	for _, backend := range []string{"memory", "redis"} {
		t.Run(backend, func(t *testing.T) {
			store, key := backendStore(t, backend)
			ctx := context.Background()
			if err := store.Set(ctx, key("state"), "old", time.Minute); err != nil {
				t.Fatal(err)
			}
			if err := store.Set(ctx, key("state"), "new", time.Minute); err != nil {
				t.Fatal(err)
			}
			canceled, cancel := context.WithCancel(ctx)
			cancel()
			if _, err := store.Take(canceled, key("state")); !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			var winners atomic.Int32
			var group sync.WaitGroup
			for range 32 {
				group.Go(func() {
					value, err := store.Take(ctx, key("state"))
					if err == nil {
						winners.Add(1)
						if value != "new" {
							t.Error("replacement lost", value)
						}
					} else if !errors.Is(err, ErrMissing) {
						t.Error(err)
					}
				})
			}
			group.Wait()
			if winners.Load() != 1 {
				t.Fatal("consumption winners", winners.Load())
			}
			if err := store.Set(ctx, key("empty"), "", time.Minute); err != nil {
				t.Fatal(err)
			}
			if value, err := store.Take(ctx, key("empty")); err != nil || value != "" {
				t.Fatal("empty value treated as missing", value, err)
			}
			rule := Counter{Key: key("cancel"), Limit: 1, Window: time.Minute}
			if allowed, err := store.Allow(canceled, []Counter{rule}); allowed || !errors.Is(err, context.Canceled) {
				t.Fatal(allowed, err)
			}
			if allowed, err := store.Allow(ctx, []Counter{rule}); err != nil || !allowed {
				t.Fatal("canceled attempt counted", allowed, err)
			}
			if _, err := store.Take(ctx, rule.Key); !errors.Is(err, ErrType) {
				t.Fatal("counter consumed as state", err)
			}
			if allowed, err := store.Allow(ctx, []Counter{rule}); err != nil || allowed {
				t.Fatal("counter changed after invalid take", allowed, err)
			}
			if err := store.Close(); err != nil {
				t.Fatal(err)
			}
			if err := store.Close(); err != nil {
				t.Fatal("close not idempotent", err)
			}
			if err := store.Set(ctx, key("after"), "secret", time.Minute); !errors.Is(err, ErrClosed) {
				t.Fatal(err)
			}
			if _, err := store.Take(ctx, key("after")); !errors.Is(err, ErrClosed) {
				t.Fatal(err)
			}
			if allowed, err := store.Allow(ctx, []Counter{rule}); allowed || !errors.Is(err, ErrClosed) {
				t.Fatal(allowed, err)
			}
			if err := store.Ping(ctx); !errors.Is(err, ErrClosed) {
				t.Fatal(err)
			}
		})
	}
}

func TestBackendFixedWindowDoesNotSlideAndLimitsConcurrency(t *testing.T) {
	for _, backend := range []string{"memory", "redis"} {
		t.Run(backend, func(t *testing.T) {
			store, key := backendStore(t, backend)
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			rule := Counter{Key: key("concurrent"), Limit: 5, Window: time.Minute}
			var winners atomic.Int32
			var group sync.WaitGroup
			for range 32 {
				group.Go(func() {
					allowed, err := store.Allow(ctx, []Counter{rule})
					if err != nil {
						t.Error(err)
					} else if allowed {
						winners.Add(1)
					}
				})
			}
			group.Wait()
			if winners.Load() != 5 {
				t.Fatal("rate admission count", winners.Load())
			}
			window := Counter{Key: key("window"), Limit: 1, Window: 30 * time.Millisecond}
			if allowed, err := store.Allow(ctx, []Counter{window}); err != nil || !allowed {
				t.Fatal(allowed, err)
			}
			ticker := time.NewTicker(2 * time.Millisecond)
			defer ticker.Stop()
			denials := 0
			for {
				select {
				case <-ctx.Done():
					t.Fatal("fixed window extended by denied attempts")
				case <-ticker.C:
				}
				allowed, err := store.Allow(ctx, []Counter{window})
				if err != nil {
					t.Fatal(err)
				}
				if allowed {
					break
				}
				denials++
			}
			if denials == 0 {
				t.Fatal("window did not deny a repeated attempt")
			}
		})
	}
}

func TestBackendCounterIntegerPrecisionAndOverflow(t *testing.T) {
	for _, backend := range []string{"memory", "redis"} {
		t.Run(backend, func(t *testing.T) {
			store, key := backendStore(t, backend)
			ctx := context.Background()
			for _, limit := range []int64{1<<53 + 1, math.MaxInt64} {
				name := key(fmt.Sprint(limit))
				switch s := store.(type) {
				case *Memory:
					s.entries[name] = entry{counter: true, count: limit - 1, expires: time.Now().Add(time.Minute)}
				case *Redis:
					if err := s.client.HSet(ctx, name, "count", limit-1).Err(); err != nil {
						t.Fatal(err)
					}
					if err := s.client.PExpire(ctx, name, time.Minute).Err(); err != nil {
						t.Fatal(err)
					}
				}
				rules := []Counter{{Key: name, Limit: limit, Window: time.Minute}}
				if allowed, err := store.Allow(ctx, rules); err != nil || !allowed {
					t.Fatal("last slot rejected", allowed, err)
				}
				for range 2 {
					if allowed, err := store.Allow(ctx, rules); err != nil || allowed {
						t.Fatal("precision loss or overflow reopened limit", allowed, err)
					}
				}
			}
		})
	}
}

func TestMemoryCapacityFailureDoesNotPartiallyConsume(t *testing.T) {
	store := NewMemory(1)
	defer store.Close()
	ctx := context.Background()
	first := Counter{Key: "first", Limit: 2, Window: time.Minute}
	if allowed, err := store.Allow(ctx, []Counter{first}); err != nil || !allowed {
		t.Fatal(allowed, err)
	}
	if allowed, err := store.Allow(ctx, []Counter{first, {Key: "second", Limit: 1, Window: time.Minute}}); allowed || !errors.Is(err, ErrCapacity) {
		t.Fatal(allowed, err)
	}
	if allowed, err := store.Allow(ctx, []Counter{first}); err != nil || !allowed {
		t.Fatal("capacity failure consumed first counter", allowed, err)
	}
}

func TestBackendDeniedBatchCountsEveryAttempt(t *testing.T) {
	for _, backend := range []string{"memory", "redis"} {
		t.Run(backend, func(t *testing.T) {
			store, key := backendStore(t, backend)
			ctx := context.Background()
			first := Counter{Key: key("first"), Limit: 10, Window: time.Minute}
			second := Counter{Key: key("second"), Limit: 1, Window: time.Minute}
			if allowed, err := store.Allow(ctx, []Counter{first, second}); err != nil || !allowed {
				t.Fatal(allowed, err)
			}
			if allowed, err := store.Allow(ctx, []Counter{first, second}); err != nil || allowed {
				t.Fatal(allowed, err)
			}
			first.Limit = 2
			if allowed, err := store.Allow(ctx, []Counter{first}); err != nil || allowed {
				t.Fatal("denied batch did not count its other counter", allowed, err)
			}
		})
	}
}

func TestAtomicRiskCounters(t *testing.T) {
	for _, backend := range []string{"memory", "redis"} {
		t.Run(backend, func(t *testing.T) {
			s, key := backendStore(t, backend)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			keys := []string{key("pair"), key("account"), key("ip")}
			var writes sync.WaitGroup
			for range 6 {
				writes.Go(func() {
					if e := s.Update(ctx, keys, time.Minute, func(vals []string) error {
						for i := range vals {
							vals[i] += "x"
						}
						return nil
					}); e != nil {
						t.Error(e)
					}
				})
			}
			writes.Wait()
			if e := s.Update(ctx, keys, time.Minute, func(vals []string) error { clear(vals); return ErrInvalid }); !errors.Is(e, ErrInvalid) {
				t.Fatal(e)
			}
			for _, k := range keys {
				v, e := s.Take(ctx, k)
				if e != nil || v != "xxxxxx" {
					t.Fatalf("lost atomic increment: %q, %v", v, e)
				}
			}
		})
	}
}
