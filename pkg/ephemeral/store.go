// Package ephemeral provides bounded temporary state and atomic rate counters.
// Package ephemeral 提供有界临时状态与原子限流计数。
package ephemeral

import (
	"context"
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

var ErrMissing = errors.New("temporary state not found")
var ErrCapacity = errors.New("temporary state capacity exhausted")
var ErrInvalid = errors.New("invalid temporary state input")
var ErrClosed = errors.New("temporary store closed")
var ErrType = errors.New("temporary state type mismatch")

// Counter defines one fixed-window limit; a batch counts attempts on all counters atomically, even when denied.
// Counter 定义一个固定窗口额度；批次原子计入所有计数器的尝试，包含被拒绝的请求。
type Counter struct {
	Key    string
	Limit  int64
	Window time.Duration
}

// Store abstracts disposable state; Take consumes a state value at most once.
// Store 抽象可丢弃状态；Take 最多消费一次状态值。
// Set replaces an existing key. State values and counters cannot be consumed as each other's type.
// Set 覆盖已有键；状态值与计数器不能以另一类型消费。
// TTLs and windows must be at least one millisecond; fractional milliseconds are truncated.
// TTL 和窗口至少为一毫秒；不足整毫秒的部分截断。
// A fixed window starts at the first attempt, and subsequent attempts do not extend it.
// 固定窗口从首次尝试开始，后续尝试不延长窗口。
// Invalid input or a type mismatch changes no active data; canceled operations are rejected before mutation.
// 无效输入或类型不匹配不修改有效数据；在执行变更前检查取消。
// Cancellation after a Redis command is sent cannot prove that the server made no change.
// Redis 命令发出后发生取消，不能证明服务端未产生变更。
type Store interface {
	Update(context.Context, []string, time.Duration, func([]string) error) error
	Set(context.Context, string, string, time.Duration) error
	Take(context.Context, string) (string, error)
	Allow(context.Context, []Counter) (bool, error)
	AllowDelay(context.Context, []Counter) (time.Duration, error)
	Ping(context.Context) error
	Close() error
}

type entry struct {
	value   string
	count   int64
	counter bool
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
	if ctx == nil {
		return ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.closed {
		return ErrClosed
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
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.check(ctx); err != nil {
		return err
	}
	if err := validateState(key, ttl); err != nil {
		return err
	}
	ttl = ttl.Truncate(time.Millisecond)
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
	if key == "" {
		return "", ErrInvalid
	}
	e, ok := m.entries[key]
	if !ok || !e.expires.After(time.Now()) {
		delete(m.entries, key)
		return "", ErrMissing
	}
	if e.counter {
		return "", ErrType
	}
	delete(m.entries, key)
	return e.value, nil
}
func (m *Memory) Allow(ctx context.Context, counters []Counter) (bool, error) {
	delay, e := m.AllowDelay(ctx, counters)
	return e == nil && delay == 0, e
}
func (m *Memory) AllowDelay(ctx context.Context, counters []Counter) (time.Duration, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.check(ctx); err != nil {
		return 0, err
	}
	if err := validateCounters(counters); err != nil {
		return 0, err
	}
	now := time.Now()
	missing := 0
	for _, c := range counters {
		e, ok := m.entries[c.Key]
		if ok && e.expires.After(now) && !e.counter {
			return 0, ErrType
		}
		if !ok {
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
			return 0, ErrCapacity
		}
	}
	var retry time.Duration
	for _, c := range counters {
		e := m.entries[c.Key]
		if !e.expires.After(now) {
			e = entry{counter: true, expires: now.Add(c.Window.Truncate(time.Millisecond))}
		}
		if e.count >= c.Limit {
			retry = max(retry, e.expires.Sub(now))
		}
		if e.count < math.MaxInt64 {
			e.count++
		}
		m.entries[c.Key] = e
	}
	return retry, nil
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

// Usage reports retained entries and configured entry capacity; expired entries may remain until an operation reclaims them.
// Usage 返回保留条目数和配置的条目容量；过期条目可能保留到操作回收它们时。
func (m *Memory) Usage() (entries, capacity int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.entries), m.capacity
}

func validateState(key string, ttl time.Duration) error {
	if key == "" || ttl < time.Millisecond {
		return ErrInvalid
	}
	return nil
}
func validateCounters(counters []Counter) error {
	if len(counters) == 0 {
		return ErrInvalid
	}
	seen := make(map[string]bool, len(counters))
	for _, c := range counters {
		if c.Key == "" || c.Limit < 1 || c.Window < time.Millisecond || seen[c.Key] {
			return ErrInvalid
		}
		seen[c.Key] = true
	}
	return nil
}

type Redis struct {
	client    *redis.Client
	closed    atomic.Bool
	closeOnce sync.Once
	closeErr  error
}

// NewRedis transfers ownership of the Redis client to the store, including its closure.
// NewRedis 将 Redis 客户端及关闭职责交给存储。
func NewRedis(client *redis.Client) *Redis { return &Redis{client: client} }
func (r *Redis) check(ctx context.Context) error {
	if ctx == nil {
		return ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.closed.Load() {
		return ErrClosed
	}
	if r.client == nil {
		return ErrInvalid
	}
	return nil
}
func redisError(err error) error {
	switch {
	case errors.Is(err, redis.Nil):
		return ErrMissing
	case errors.Is(err, redis.ErrClosed):
		return ErrClosed
	case err != nil && redis.HasErrorPrefix(err, "EPHEMERAL_TYPE"):
		return ErrType
	default:
		return err
	}
}
func (r *Redis) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	if err := r.check(ctx); err != nil {
		return err
	}
	if err := validateState(key, ttl); err != nil {
		return err
	}
	return redisError(r.client.Set(ctx, key, value, ttl.Truncate(time.Millisecond)).Err())
}

var takeScript = redis.NewScript(`
local kind=redis.call('TYPE',KEYS[1]).ok
if kind=='none' then return false end
if kind~='string' then return redis.error_reply('EPHEMERAL_TYPE') end
return redis.call('GETDEL',KEYS[1])
`)

func (r *Redis) Take(ctx context.Context, key string) (string, error) {
	if err := r.check(ctx); err != nil {
		return "", err
	}
	if key == "" {
		return "", ErrInvalid
	}
	value, err := takeScript.Run(ctx, r.client, []string{key}).Text()
	return value, redisError(err)
}

// allowScript checks all types before writes; decimal string comparisons retain the full int64 range in Lua.
// allowScript 在写入前检查所有类型；十进制字符串比较在 Lua 中保留完整 int64 范围。
var allowScript = redis.NewScript(`
local maximum='9223372036854775807'
local function less(a,b)
 if #a~=#b then return #a<#b end
 return a<b
end
local counts={}
local fresh={}
for i=1,#KEYS do
 local kind=redis.call('TYPE',KEYS[i]).ok
 local count='0'
 if kind=='hash' then
  count=redis.call('HGET',KEYS[i],'count')
  if not count or (count~='0' and not string.match(count,'^[1-9]%d*$')) or less(maximum,count) or redis.call('PTTL',KEYS[i])<0 then
   return redis.error_reply('EPHEMERAL_TYPE')
  end
 elseif kind~='none' then
  return redis.error_reply('EPHEMERAL_TYPE')
 end
 counts[i]=count
 fresh[i]=(kind=='none')
end
local blocked=0
for i=1,#KEYS do
 if not less(counts[i],ARGV[(i-1)*2+1]) then blocked=math.max(blocked,1,redis.call('PTTL',KEYS[i])) end
 if fresh[i] then
  redis.call('HSET',KEYS[i],'count',0)
  redis.call('PEXPIRE',KEYS[i],ARGV[(i-1)*2+2])
 end
 if less(counts[i],maximum) then redis.call('HINCRBY',KEYS[i],'count',1) end
end
return blocked
`)

func (r *Redis) Allow(ctx context.Context, counters []Counter) (bool, error) {
	delay, e := r.AllowDelay(ctx, counters)
	return e == nil && delay == 0, e
}
func (r *Redis) AllowDelay(ctx context.Context, counters []Counter) (time.Duration, error) {
	if err := r.check(ctx); err != nil {
		return 0, err
	}
	if err := validateCounters(counters); err != nil {
		return 0, err
	}
	keys := make([]string, 0, len(counters))
	args := make([]any, 0, 2*len(counters))
	for _, c := range counters {
		keys = append(keys, c.Key)
		args = append(args, c.Limit, c.Window.Milliseconds())
	}
	blocked, err := allowScript.Run(ctx, r.client, keys, args...).Int64()
	if err != nil {
		return 0, redisError(err)
	}
	return time.Duration(blocked) * time.Millisecond, nil
}
func (r *Redis) Ping(ctx context.Context) error {
	if err := r.check(ctx); err != nil {
		return err
	}
	return redisError(r.client.Ping(ctx).Err())
}
func (r *Redis) Close() error {
	r.closeOnce.Do(func() {
		r.closed.Store(true)
		if r.client != nil {
			r.closeErr = r.client.Close()
			if errors.Is(r.closeErr, redis.ErrClosed) {
				r.closeErr = nil
			}
		}
	})
	return r.closeErr
}

// Update changes related temporary values atomically. The callback may run again on Redis contention.
// Update 原子修改关联临时值，Redis 写冲突时可能重新计算。
func (m *Memory) Update(ctx context.Context, keys []string, ttl time.Duration, f func([]string) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e := m.check(ctx); e != nil {
		return e
	}
	now := time.Now()
	if len(m.entries)+len(keys) > m.capacity {
		m.sweep(now)
	}
	missing := 0
	vals := make([]string, len(keys))
	for i, k := range keys {
		if e := validateState(k, ttl); e != nil {
			return e
		}
		v, ok := m.entries[k]
		if !ok {
			missing++
		}
		if v.expires.After(now) {
			if v.counter {
				return ErrType
			}
			vals[i] = v.value
		}
	}
	if len(m.entries)+missing > m.capacity {
		return ErrCapacity
	}
	if err := f(vals); err != nil {
		return err
	}
	for i, k := range keys {
		if vals[i] == "" {
			delete(m.entries, k)
		} else {
			m.entries[k] = entry{value: vals[i], expires: now.Add(ttl)}
		}
	}
	return nil
}
func (r *Redis) Update(ctx context.Context, keys []string, ttl time.Duration, f func([]string) error) error {
	if e := r.check(ctx); e != nil {
		return e
	}
	for _, k := range keys {
		if e := validateState(k, ttl); e != nil {
			return e
		}
	}
	for attempt := 0; attempt < 12; attempt++ {
		err := r.client.Watch(ctx, func(tx *redis.Tx) error {
			raw, e := tx.MGet(ctx, keys...).Result()
			if e != nil {
				return e
			}
			vals := make([]string, len(keys))
			for i, v := range raw {
				if v != nil {
					vals[i] = v.(string)
				}
			}
			if e = f(vals); e != nil {
				return e
			}
			_, e = tx.TxPipelined(ctx, func(p redis.Pipeliner) error {
				for i, k := range keys {
					if vals[i] == "" {
						p.Del(ctx, k)
					} else {
						p.Set(ctx, k, vals[i], ttl)
					}
				}
				return nil
			})
			return e
		}, keys...)
		if !errors.Is(err, redis.TxFailedErr) {
			return redisError(err)
		}
	}
	return redis.TxFailedErr
}
