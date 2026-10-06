package config

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"runtime/debug"
	"slices"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/spf13/viper"
)

// HotReloadKeys lists configuration keys the running process can apply without
// a restart. Extending this whitelist requires wiring a live consumer; do not
// add keys whose values are only read during startup.
// HotReloadKeys 列出进程运行时无需重启即可生效的配置键。扩展该白名单必须先接入
// 实时消费方；不要添加仅在启动期读取的键。
var HotReloadKeys = []string{"logging.level"}

// IsHotReloadable reports whether the dotted configuration key takes effect
// without a restart.
// IsHotReloadable 判断点分配置键是否无需重启即可生效。
func IsHotReloadable(key string) bool {
	return slices.Contains(HotReloadKeys, key)
}

// subscription pairs a change callback with an identity for safe unsubscribe.
// subscription 将变更回调与标识配对，以便安全退订。
type subscription struct {
	id uint64
	fn func(old, next Config)
}

// providerState is an immutable snapshot of the applied configuration. Readers
// load the pointer atomically; fields are treated as read-only.
// providerState 是已应用配置的不可变快照。读取方原子加载指针；字段视为只读。
type providerState struct {
	cfg         Config
	settings    map[string]any
	version     string
	initialized bool
}

// Provider owns the latest validated configuration and fans out changes.
// Provider 持有最新已校验的配置，并向订阅者分发变更。
//
// Apply decodes and validates each incoming Snapshot; invalid snapshots are
// rejected and the previous configuration is kept unchanged. The current value
// is swapped atomically, so Get never observes a partially updated Config.
// Apply 对每个传入的 Snapshot 先解码再校验；非法快照会被拒绝并保留原配置。
// 当前值通过原子替换更新，Get 永远不会观察到更新到一半的 Config。
type Provider struct {
	log *slog.Logger

	state atomic.Value // *providerState

	applyMu sync.Mutex

	subMu       sync.Mutex
	subscribers []subscription
	subSeq      uint64
}

// NewProvider returns a provider seeded with the boot configuration. The first
// applied snapshot becomes the baseline: it is validated but reported as an
// audit event without a changed-key list.
// NewProvider 返回以启动配置为种子的 Provider。首个被应用的快照作为基线：
// 它会经过校验并记录审计事件，但不生成变更键列表。
func NewProvider(boot Config, log *slog.Logger) *Provider {
	if log == nil {
		log = slog.Default()
	}
	p := &Provider{log: log}
	p.state.Store(&providerState{cfg: boot})
	return p
}

// Get returns the latest validated configuration as a value. The returned
// Config is a copy for practical purposes; slice fields remain shared and must
// be treated as read-only by callers.
// Get 以值的形式返回最新已校验的配置。返回的 Config 在语义上是副本；切片字段
// 仍是共享的，调用方必须将其视为只读。
func (p *Provider) Get() Config {
	if p == nil {
		return Config{}
	}
	return p.current().cfg
}

// OnChange registers fn to run after every successfully applied change and
// returns an unsubscribe function. Callbacks run on the watch goroutine and
// must return quickly; panics inside a callback are recovered and logged
// without affecting other subscribers.
// OnChange 注册 fn，在每次成功应用变更后调用，并返回退订函数。回调在监听
// goroutine 上执行且必须快速返回；回调内的 panic 会被恢复并记录日志，不影响
// 其他订阅者。
func (p *Provider) OnChange(fn func(old, next Config)) (unsubscribe func()) {
	if fn == nil {
		return func() {}
	}
	p.subMu.Lock()
	p.subSeq++
	entry := subscription{id: p.subSeq, fn: fn}
	p.subscribers = append(p.subscribers, entry)
	p.subMu.Unlock()
	return func() {
		p.subMu.Lock()
		defer p.subMu.Unlock()
		if idx := slices.IndexFunc(p.subscribers, func(s subscription) bool { return s.id == entry.id }); idx >= 0 {
			p.subscribers = slices.Delete(p.subscribers, idx, idx+1)
		}
	}
}

// Apply decodes, validates, and atomically installs a snapshot. It returns the
// changed dotted keys, or an error while keeping the previous configuration
// when the snapshot is empty, undecodable, or invalid. Repeated snapshots
// (same Version or identical content) are deduplicated and return no changes.
// Apply 对快照进行解码、校验并原子地安装。快照为空、无法解码或校验失败时返回
// 错误并保留原配置；否则返回发生变化的点分键。重复快照（Version 相同或内容
// 一致）会被去重并返回空变更。
func (p *Provider) Apply(snap Snapshot) ([]string, error) {
	if p == nil {
		return nil, errors.New("configuration provider is required")
	}
	if snap.Settings == nil {
		return nil, errors.New("configuration snapshot settings are required")
	}
	p.applyMu.Lock()
	defer p.applyMu.Unlock()

	old := p.current()
	flat := flattenSettings(snap.Settings)
	if old.initialized {
		if snap.Version != "" && snap.Version == old.version {
			return []string{}, nil
		}
		if reflect.DeepEqual(old.settings, flat) {
			return []string{}, nil
		}
	}

	next, err := decodeSnapshot(snap.Settings)
	if err != nil {
		return nil, err
	}

	changed, restart := make([]string, 0), make([]string, 0)
	if old.initialized {
		changed = changedSettingKeys(old.settings, flat)
		restart = RestartRequiredFields(old.cfg, next)
	} else {
		p.log.Info("configuration baseline loaded", "source", snap.Source, "version", snap.Version)
	}
	p.state.Store(&providerState{cfg: next, settings: flat, version: snap.Version, initialized: true})

	if len(changed) > 0 {
		// Audit only key names; values may contain credentials.
		// 审计只记录键名；值中可能包含凭据。
		p.log.Info("configuration updated", "source", snap.Source, "version", snap.Version, "changed", changed)
	}
	if len(restart) > 0 {
		p.log.Warn("configuration changes require restart to take effect", "keys", restart)
	}
	p.dispatch(old.cfg, next)
	return changed, nil
}

// Run applies the source's initial snapshot, then pumps watched revisions into
// Apply until ctx is canceled or the watch fails. Snapshot handler panics and
// rejected updates are logged without interrupting the pump. An initial failure
// keeps watching when a valid boot configuration exists. Run always closes the
// source; cancellation is normal, but close failures are returned.
// Run 应用 Source 的初始快照，然后把监听到的修订持续泵入 Apply，直到 ctx 取消
// 或监听失败。快照处理 panic 与被拒绝的更新都会记录日志且不中断泵送。初始加载
// 失败但已有合法启动配置时继续监听。Run 始终关闭 Source；取消属于正常结束，
// 但关闭失败仍会返回。
func (p *Provider) Run(ctx context.Context, src Source) (runErr error) {
	if src == nil {
		return errors.New("configuration source is required")
	}
	defer func() {
		if err := src.Close(); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("close configuration source %q: %w", src.Name(), err))
		}
	}()
	if p == nil || ctx == nil {
		return errors.New("configuration provider and context are required")
	}
	if ctx.Err() != nil {
		return nil
	}
	initial, err := src.Initial(ctx)
	if err != nil {
		err = fmt.Errorf("load initial configuration from source %q: %w", src.Name(), err)
	} else if _, applyErr := p.Apply(initial); applyErr != nil {
		err = fmt.Errorf("apply initial configuration from source %q: %w", src.Name(), applyErr)
	}
	if ctx.Err() != nil {
		return nil
	}
	if err != nil {
		if p.Get().Validate() != nil {
			return err
		}
		p.log.Warn("initial configuration rejected; keeping validated configuration and continuing to watch", "source", src.Name(), "error", err)
	}

	watchErr := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				watchErr <- fmt.Errorf("configuration watch panicked: %v", r)
			}
		}()
		watchErr <- src.Watch(ctx, p.handleSnapshot)
	}()

	select {
	case runErr = <-watchErr:
	case <-ctx.Done():
		// The Source contract guarantees Watch returns after cancellation.
		// Source 契约保证 ctx 取消后 Watch 会返回。
		runErr = <-watchErr
	}
	if ctx.Err() != nil {
		return nil
	}
	if runErr != nil {
		return fmt.Errorf("watch configuration source %q: %w", src.Name(), runErr)
	}
	return nil
}

// RestartRequiredFields diffs two configurations and returns the dotted keys of
// restart-required fields whose values are consumed only during startup. Keys
// in HotReloadKeys are excluded.
// RestartRequiredFields 对比两个配置，返回仅启动期消费、变更后需要重启才能生效
// 的点分键列表。HotReloadKeys 中的键会被排除。
func RestartRequiredFields(old, next Config) []string {
	required := make([]string, 0)
	for _, key := range diffConfigKeys(old, next) {
		if !IsHotReloadable(key) {
			required = append(required, key)
		}
	}
	sort.Strings(required)
	return required
}

// handleSnapshot wraps Apply for watch callbacks: rejections and panics are
// logged and never interrupt the pump.
// handleSnapshot 为监听回调封装 Apply：拒绝与 panic 均记录日志且不中断泵送。
func (p *Provider) handleSnapshot(snap Snapshot) {
	defer func() {
		if r := recover(); r != nil {
			p.log.Error("configuration update handler panicked", "source", snap.Source, "version", snap.Version, "panic", r, "stack", string(debug.Stack()))
		}
	}()
	if _, err := p.Apply(snap); err != nil {
		p.log.Warn("configuration update rejected; keeping previous configuration", "source", snap.Source, "version", snap.Version, "error", err)
	}
}

// dispatch fans a change out to subscribers, isolating each callback.
// dispatch 将变更分发给所有订阅者，并隔离每个回调。
func (p *Provider) dispatch(old, next Config) {
	p.subMu.Lock()
	subs := slices.Clone(p.subscribers)
	p.subMu.Unlock()
	for _, sub := range subs {
		p.notifySubscriber(sub, old, next)
	}
}

// notifySubscriber invokes one callback with panic isolation.
// notifySubscriber 在 panic 隔离下调用单个回调。
func (p *Provider) notifySubscriber(sub subscription, old, next Config) {
	defer func() {
		if r := recover(); r != nil {
			p.log.Error("configuration change subscriber panicked", "panic", r, "stack", string(debug.Stack()))
		}
	}()
	sub.fn(old, next)
}

// current returns the active state, never nil.
// current 返回当前状态，永不为 nil。
func (p *Provider) current() *providerState {
	if state, ok := p.state.Load().(*providerState); ok && state != nil {
		return state
	}
	return &providerState{}
}

// decodeSnapshot converts merged raw settings into a validated Config using
// the same decoding hooks as startup loading.
// decodeSnapshot 使用与启动加载相同的解码钩子，将合并后的原始配置转换为已校验
// 的 Config。
func decodeSnapshot(settings map[string]any) (Config, error) {
	v := viper.New()
	if err := v.MergeConfigMap(settings); err != nil {
		return Config{}, fmt.Errorf("merge configuration snapshot: %w", err)
	}
	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, fmt.Errorf("decode configuration snapshot: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("validate configuration snapshot: %w", err)
	}
	return cfg, nil
}

// flattenSettings converts nested maps into dotted keys for diffing.
// flattenSettings 将嵌套映射展开为点分键以便对比。
func flattenSettings(settings map[string]any) map[string]any {
	flat := make(map[string]any, len(settings))
	var walk func(prefix string, values map[string]any)
	walk = func(prefix string, values map[string]any) {
		for key, value := range values {
			name := key
			if prefix != "" {
				name = prefix + "." + key
			}
			if nested, ok := value.(map[string]any); ok {
				walk(name, nested)
				continue
			}
			flat[name] = value
		}
	}
	walk("", settings)
	return flat
}

// changedSettingKeys returns the sorted union difference of two flattened
// settings maps.
// changedSettingKeys 返回两个扁平化配置映射的有序差集。
func changedSettingKeys(old, next map[string]any) []string {
	changed := make([]string, 0)
	for key, value := range old {
		other, ok := next[key]
		if !ok || !reflect.DeepEqual(value, other) {
			changed = append(changed, key)
		}
	}
	for key, value := range next {
		other, ok := old[key]
		if !ok || !reflect.DeepEqual(other, value) {
			if !slices.Contains(changed, key) {
				changed = append(changed, key)
			}
		}
	}
	sort.Strings(changed)
	return changed
}

// diffConfigKeys compares two Config values field by field using mapstructure
// tags to build dotted key names.
// diffConfigKeys 逐字段对比两个 Config，使用 mapstructure 标签构造点分键名。
func diffConfigKeys(old, next Config) []string {
	changed := make([]string, 0)
	diffValue(reflect.ValueOf(old), reflect.ValueOf(next), "", &changed)
	return changed
}

// diffValue recursively walks struct fields; leaves are compared with
// reflect.DeepEqual, which also handles slices and time.Duration values.
// diffValue 递归遍历结构体字段；叶子值用 reflect.DeepEqual 比较，同样适用于
// 切片与 time.Duration。
func diffValue(old, next reflect.Value, prefix string, changed *[]string) {
	if old.Kind() == reflect.Struct {
		for i := range old.NumField() {
			tag := old.Type().Field(i).Tag.Get("mapstructure")
			if tag == "" || tag == "-" {
				continue
			}
			name := tag
			if prefix != "" {
				name = prefix + "." + tag
			}
			diffValue(old.Field(i), next.Field(i), name, changed)
		}
		return
	}
	if !reflect.DeepEqual(old.Interface(), next.Interface()) {
		*changed = append(*changed, prefix)
	}
}
