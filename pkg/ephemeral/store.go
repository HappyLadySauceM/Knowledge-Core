// Package ephemeral provides bounded temporary state and atomic rate counters.
// Package ephemeral 提供有界临时状态与原子限流计数。
package ephemeral

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

var ErrMissing = errors.New("temporary state not found")
var ErrCapacity = errors.New("temporary state capacity exhausted")

// Counter defines one fixed-window limit; a batch consumes all counters atomically.
// Counter 定义一个固定窗口额度；批次原子消费所有计数器。
type Counter struct {
	Key    string
	Limit  int64
	Window time.Duration
}

// Store abstracts disposable state; Take consumes a value exactly once.
// Store 抽象可丢弃状态；Take 只允许一次消费。
type Store interface {
	Set(context.Context, string, string, time.Duration) error
	Take(context.Context, string) (string, error)
	Allow(context.Context, []Counter) (bool, error)
	Ping(context.Context) error
	Close() error
}

type entry struct {
	value   string
	count   int64
	expires time.Time
}
type Memory struct {
	mu       sync.Mutex
	entries  map[string]entry
	capacity int
	closed   bool
}

// NewMemory allocates at most capacity entries, without a background goroutine.
// NewMemory 最多分配 capacity 个条目，不创建后台 goroutine。
func NewMemory(capacity int) *Memory {
	return &Memory{entries: make(map[string]entry), capacity: capacity}
}
func (m *Memory) check(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.closed {
		return errors.New("temporary store closed")
	}
	return nil
}
func (m *Memory) sweep(now time.Time) {
	for key, e := range m.entries {
		if !e.expires.After(now) {
			delete(m.entries, key)
		}
	}
}
func (m *Memory) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	if ttl <= 0 || key == "" {
		return errors.New("invalid temporary state")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.check(ctx); err != nil {
		return err
	}
	now := time.Now()
	if _, ok := m.entries[key]; !ok && len(m.entries) >= m.capacity {
		m.sweep(now)
		if len(m.entries) >= m.capacity {
			return ErrCapacity
		}
	}
	m.entries[key] = entry{value: value, expires: now.Add(ttl)}
	return nil
}
func (m *Memory) Take(ctx context.Context, key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.check(ctx); err != nil {
		return "", err
	}
	e, ok := m.entries[key]
	delete(m.entries, key)
	if !ok || !e.expires.After(time.Now()) {
		return "", ErrMissing
	}
	return e.value, nil
}
func (m *Memory) Allow(ctx context.Context, counters []Counter) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.check(ctx); err != nil {
		return false, err
	}
	if len(counters) == 0 {
		return false, errors.New("empty rate batch")
	}
	now := time.Now()
	missing := 0
	seen := map[string]bool{}
	for _, c := range counters {
		if c.Key == "" || c.Limit < 1 || c.Window <= 0 || seen[c.Key] {
			return false, errors.New("invalid rate counter")
		}
		seen[c.Key] = true
		if _, ok := m.entries[c.Key]; !ok {
			missing++
		}
	}
	if len(m.entries)+missing > m.capacity {
		m.sweep(now)
		missing = 0
		for _, c := range counters {
			if _, ok := m.entries[c.Key]; !ok {
				missing++
			}
		}
		if len(m.entries)+missing > m.capacity {
			return false, ErrCapacity
		}
	}
	allowed := true
	for _, c := range counters {
		e := m.entries[c.Key]
		if !e.expires.After(now) {
			e = entry{expires: now.Add(c.Window)}
		}
		if e.count <= c.Limit {
			e.count++
		}
		if e.count > c.Limit {
			allowed = false
		}
		m.entries[c.Key] = e
	}
	return allowed, nil
}
func (m *Memory) Ping(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.check(ctx)
}
func (m *Memory) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	clear(m.entries)
	return nil
}

type Redis struct{ client *redis.Client }

// NewRedis binds temporary state to the caller-owned Redis client.
// NewRedis 将临时状态绑定到调用者提供的 Redis 客户端。
func NewRedis(client *redis.Client) *Redis { return &Redis{client: client} }
func (r *Redis) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	return r.client.Set(ctx, key, value, ttl).Err()
}
func (r *Redis) Take(ctx context.Context, key string) (string, error) {
	v, err := r.client.GetDel(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		err = ErrMissing
	}
	return v, err
}
func (r *Redis) Allow(ctx context.Context, counters []Counter) (bool, error) {
	keys := make([]string, 0, len(counters))
	args := make([]any, 0, 2*len(counters))
	for _, c := range counters {
		if c.Key == "" || c.Limit < 1 || c.Window <= 0 {
			return false, errors.New("invalid rate counter")
		}
		keys = append(keys, c.Key)
		args = append(args, c.Limit, c.Window.Milliseconds())
	}
	if len(keys) == 0 {
		return false, errors.New("empty rate batch")
	}
	blocked, err := r.client.Eval(ctx, `local blocked=0; for i=1,#KEYS do local n=redis.call('INCR',KEYS[i]); if n==1 then redis.call('PEXPIRE',KEYS[i],ARGV[(i-1)*2+2]) end; if n>tonumber(ARGV[(i-1)*2+1]) then blocked=1 end end; return blocked`, keys, args...).Int64()
	return blocked == 0, err
}
func (r *Redis) Ping(ctx context.Context) error { return r.client.Ping(ctx).Err() }
func (r *Redis) Close() error                   { return r.client.Close() }
