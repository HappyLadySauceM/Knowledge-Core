package config

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
)

// snapshotSettings returns fully merged default settings for tests.
// snapshotSettings 返回测试用的完全合并后的默认配置。
func snapshotSettings(t *testing.T) map[string]any {
	t.Helper()
	return configuredViper(t).AllSettings()
}

// setSetting replaces a nested value addressed by its dotted key path.
// setSetting 按点分键路径替换嵌套值。
func setSetting(settings map[string]any, path []string, value any) map[string]any {
	current := settings
	for _, key := range path[:len(path)-1] {
		next, ok := current[key].(map[string]any)
		if !ok {
			next = map[string]any{}
			current[key] = next
		}
		current = next
	}
	current[path[len(path)-1]] = value
	return settings
}

// snapshot builds a Snapshot with a distinct version for tests.
// snapshot 为测试构建携带唯一版本的 Snapshot。
func snapshot(version string, settings map[string]any) Snapshot {
	return Snapshot{Settings: settings, Version: version, Source: "test"}
}

// waitFor polls cond until it holds or the deadline expires.
// waitFor 轮询 cond 直到条件成立或超时。
func waitFor(t *testing.T, message string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", message)
}

// TestProviderGetReturnsBootConfig verifies the provider starts from the seed.
// TestProviderGetReturnsBootConfig 验证 Provider 以启动配置为初始值。
func TestProviderGetReturnsBootConfig(t *testing.T) {
	boot := Config{Logging: LoggingConfig{Level: "info"}}
	p := NewProvider(boot, slog.Default())
	if got := p.Get(); got.Logging.Level != "info" {
		t.Fatalf("Get().Logging.Level = %q, want boot value %q", got.Logging.Level, "info")
	}
}

// TestApplyValidSnapshotUpdatesConfiguration covers baseline handling, changed
// keys, and the hot-reload path.
// TestApplyValidSnapshotUpdatesConfiguration 覆盖基线处理、变更键与热更路径。
func TestApplyValidSnapshotUpdatesConfiguration(t *testing.T) {
	p := NewProvider(Config{}, slog.Default())

	// First apply is the baseline: no changed keys are reported.
	// 首次应用是基线：不报告变更键。
	if changed, err := p.Apply(snapshot("v1", snapshotSettings(t))); err != nil || changed == nil || len(changed) != 0 {
		t.Fatalf("baseline apply changed=%v err=%v, want empty", changed, err)
	}

	settings := snapshotSettings(t)
	setSetting(settings, []string{"logging", "level"}, "debug")
	changed, err := p.Apply(snapshot("v2", settings))
	if err != nil {
		t.Fatalf("apply debug snapshot: %v", err)
	}
	if len(changed) != 1 || changed[0] != "logging.level" {
		t.Fatalf("changed keys = %v, want [logging.level]", changed)
	}
	if got := p.Get(); got.Logging.Level != "debug" {
		t.Fatalf("Get().Logging.Level = %q, want debug", got.Logging.Level)
	}
}

// TestApplyInvalidSnapshotKeepsPrevious ensures rejected updates never leak.
// TestApplyInvalidSnapshotKeepsPrevious 确保被拒绝的更新不会泄漏到运行状态。
func TestApplyInvalidSnapshotKeepsPrevious(t *testing.T) {
	p := NewProvider(Config{}, slog.Default())
	if _, err := p.Apply(snapshot("v1", snapshotSettings(t))); err != nil {
		t.Fatalf("apply baseline: %v", err)
	}

	settings := snapshotSettings(t)
	setSetting(settings, []string{"server", "port"}, 0)
	if _, err := p.Apply(snapshot("v2", settings)); err == nil || !strings.Contains(err.Error(), "server.port") {
		t.Fatalf("error = %v, want a server.port validation failure", err)
	}
	if got := p.Get(); got.Server.Port <= 0 {
		t.Fatalf("previous configuration was replaced by an invalid snapshot: port=%d", got.Server.Port)
	}
}

// TestApplyDeduplicatesByVersionAndContent prevents redundant swaps and audits.
// TestApplyDeduplicatesByVersionAndContent 防止冗余替换与重复审计。
func TestApplyDeduplicatesByVersionAndContent(t *testing.T) {
	p := NewProvider(Config{}, slog.Default())
	settings := snapshotSettings(t)
	if _, err := p.Apply(snapshot("v1", settings)); err != nil {
		t.Fatalf("apply baseline: %v", err)
	}

	var notifications int
	baselineLevel := p.Get().Logging.Level
	p.OnChange(func(old, next Config) { notifications++ })
	differentSettings := snapshotSettings(t)
	setSetting(differentSettings, []string{"logging", "level"}, "debug")
	if changed, err := p.Apply(snapshot("v1", differentSettings)); err != nil || changed == nil || len(changed) != 0 {
		t.Fatalf("same-version snapshot changed=%v err=%v, want deduplication", changed, err)
	}
	if got := p.Get().Logging.Level; got != baselineLevel || notifications != 0 {
		t.Fatalf("same-version snapshot was applied: level=%q notifications=%d", got, notifications)
	}
	if changed, err := p.Apply(snapshot("v2", settings)); err != nil || changed == nil || len(changed) != 0 {
		t.Fatalf("same-content snapshot changed=%v err=%v, want deduplication", changed, err)
	}
	if notifications != 0 {
		t.Fatalf("same-content snapshot notified subscribers %d times", notifications)
	}
}

// TestApplyNilSettingsFails guards against sources emitting empty snapshots.
// TestApplyNilSettingsFails 防御 Source 发出空快照。
func TestApplyNilSettingsFails(t *testing.T) {
	p := NewProvider(Config{}, slog.Default())
	if _, err := p.Apply(snapshot("v1", nil)); err == nil {
		t.Fatal("nil settings accepted, want an error")
	}
}

// TestOnChangeDispatchAndUnsubscribe verifies subscription lifecycle and
// panic isolation between subscribers.
// TestOnChangeDispatchAndUnsubscribe 验证订阅生命周期与订阅者之间的 panic 隔离。
func TestOnChangeDispatchAndUnsubscribe(t *testing.T) {
	p := NewProvider(Config{}, slog.Default())
	if _, err := p.Apply(snapshot("v1", snapshotSettings(t))); err != nil {
		t.Fatalf("apply baseline: %v", err)
	}

	type event struct{ level string }
	events := make(chan event, 4)
	subscribe := func(old, next Config) { events <- event{level: next.Logging.Level} }
	var panicCalls int
	unsubscribe := p.OnChange(func(old, next Config) {
		panicCalls++
		panic("boom")
	})
	p.OnChange(subscribe)

	settings := snapshotSettings(t)
	setSetting(settings, []string{"logging", "level"}, "debug")
	if _, err := p.Apply(snapshot("v2", settings)); err != nil {
		t.Fatalf("apply debug snapshot: %v", err)
	}
	select {
	case evt := <-events:
		if evt.level != "debug" {
			t.Fatalf("subscriber level = %q, want debug", evt.level)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("subscriber was not notified")
	}
	if panicCalls != 1 {
		t.Fatalf("panicking subscriber called %d times, want 1", panicCalls)
	}
	unsubscribe()

	settings = snapshotSettings(t)
	setSetting(settings, []string{"logging", "level"}, "warn")
	if _, err := p.Apply(snapshot("v3", settings)); err != nil {
		t.Fatalf("apply warn snapshot: %v", err)
	}
	select {
	case evt := <-events:
		if evt.level != "warn" {
			t.Fatalf("subscriber level = %q, want warn", evt.level)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("subscriber was not notified after unsubscribe")
	}
	if panicCalls != 1 {
		t.Fatalf("unsubscribed callback ran again: calls=%d", panicCalls)
	}
}

// TestRestartRequiredFields classifies changed keys between hot and restart.
// TestRestartRequiredFields 对变更键进行热更与重启类别的划分。
func TestRestartRequiredFields(t *testing.T) {
	base := Config{Logging: LoggingConfig{Level: "info"}}

	logOnly := base
	logOnly.Logging.Level = "debug"
	if got := RestartRequiredFields(base, logOnly); len(got) != 0 {
		t.Fatalf("restart-required = %v, want empty for a hot-reload key", got)
	}

	cacheMoved := base
	cacheMoved.Cache.Host = "redis-internal"
	if got := RestartRequiredFields(base, cacheMoved); len(got) != 1 || got[0] != "cache.host" {
		t.Fatalf("restart-required = %v, want [cache.host]", got)
	}

	proxies := base
	proxies.Server.TrustedProxies = []string{"10.0.0.0/8"}
	got := RestartRequiredFields(base, proxies)
	if len(got) != 1 || got[0] != "server.trusted-proxies" {
		t.Fatalf("restart-required = %v, want [server.trusted-proxies]", got)
	}
}

// TestConcurrentGetAndApply exercises the race surface under -race.
// TestConcurrentGetAndApply 在 -race 下检验并发读写。
func TestConcurrentGetAndApply(t *testing.T) {
	p := NewProvider(Config{}, slog.Default())
	if _, err := p.Apply(snapshot("v1", snapshotSettings(t))); err != nil {
		t.Fatalf("apply baseline: %v", err)
	}

	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := range 200 {
			settings := snapshotSettings(t)
			setSetting(settings, []string{"logging", "level"}, []string{"debug", "info", "warn"}[i%3])
			if _, err := p.Apply(snapshot(fmt.Sprintf("v-%d", i), settings)); err != nil {
				t.Errorf("apply %d: %v", i, err)
				return
			}
		}
		done <- struct{}{}
	}()
	go func() {
		defer wg.Done()
		for {
			select {
			case <-done:
				return
			default:
				_ = p.Get()
			}
		}
	}()
	wg.Wait()
}

// snapshotSource is a controllable in-memory Source for Run tests.
// snapshotSource 是供 Run 测试使用的可控内存 Source。
type snapshotSource struct {
	initial    Snapshot
	initialErr error
	closeErr   error
	closed     chan struct{}

	emitOnce chan Snapshot
}

func newSnapshotSource(initial Snapshot) *snapshotSource {
	return &snapshotSource{initial: initial, closed: make(chan struct{}), emitOnce: make(chan Snapshot, 1)}
}

func (s *snapshotSource) Name() string { return "test" }

func (s *snapshotSource) Initial(_ context.Context) (Snapshot, error) { return s.initial, s.initialErr }

func (s *snapshotSource) Watch(ctx context.Context, notify func(Snapshot)) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case snap := <-s.emitOnce:
		notify(snap)
		<-ctx.Done()
		return ctx.Err()
	}
}

func (s *snapshotSource) Close() error { close(s.closed); return s.closeErr }

// TestRunRecoversInitialFailure checks recovery from reading, decoding, and validation failures.
// TestRunRecoversInitialFailure 检查读取、解码和校验失败后的恢复。
func TestRunRecoversInitialFailure(t *testing.T) {
	for _, failure := range []string{"read", "decode", "validate"} {
		t.Run(failure, func(t *testing.T) {
			settings := snapshotSettings(t)
			boot, err := decodeSnapshot(settings)
			if err != nil {
				t.Fatal(err)
			}
			src := newSnapshotSource(snapshot("invalid", settings))
			switch failure {
			case "read":
				src.initialErr = errors.New("file temporarily unavailable")
			case "decode":
				setSetting(settings, []string{"server", "port"}, "invalid-port")
			case "validate":
				setSetting(settings, []string{"server", "port"}, 0)
			}
			handler := &captureHandler{}
			p := NewProvider(boot, slog.New(handler))
			ctx, cancel := context.WithCancel(context.Background())
			finished := make(chan error, 1)
			go func() { finished <- p.Run(ctx, src) }()
			t.Cleanup(func() {
				cancel()
				select {
				case err := <-finished:
					if err != nil {
						t.Errorf("Run: %v", err)
					}
				case <-time.After(2 * time.Second):
					t.Error("Run did not stop")
				}
			})
			waitFor(t, "initial failure warning", func() bool { return strings.Contains(handler.output(), "continuing to watch") })
			if p.Get().Server.Port != boot.Server.Port {
				t.Fatal("invalid initial configuration replaced boot configuration")
			}
			fixed := snapshotSettings(t)
			setSetting(fixed, []string{"logging", "level"}, "debug")
			src.emitOnce <- snapshot("fixed", fixed)
			waitFor(t, "recovered configuration", func() bool { return p.Get().Logging.Level == "debug" })
		})
	}
}

// TestRunClosesSourceOnFailure preserves both initialization and release errors.
// TestRunClosesSourceOnFailure 保留初始化与资源释放错误。
func TestRunClosesSourceOnFailure(t *testing.T) {
	for _, failure := range []string{"read", "decode", "validate", "cancel"} {
		t.Run(failure, func(t *testing.T) {
			src := newSnapshotSource(snapshot("invalid", map[string]any{}))
			src.closeErr = errors.New("close failed")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if failure == "read" {
				src.initialErr = errors.New("read failed")
			}
			if failure == "decode" {
				src.initial = snapshot("invalid", map[string]any{"server": map[string]any{"port": "invalid-port"}})
			}
			if failure == "cancel" {
				cancel()
			}
			err := NewProvider(Config{}, discardLogger()).Run(ctx, src)
			if !errors.Is(err, src.closeErr) {
				t.Fatalf("Run = %v, want close error", err)
			}
			if failure == "read" && !errors.Is(err, src.initialErr) {
				t.Fatalf("Run = %v, want read error", err)
			}
			select {
			case <-src.closed:
			default:
				t.Fatal("source was not closed")
			}
		})
	}
}

// TestRunAppliesBaselineStreamsAndStopsGracefully covers the full pump path.
// TestRunAppliesBaselineStreamsAndStopsGracefully 覆盖完整的泵送路径。
func TestRunAppliesBaselineStreamsAndStopsGracefully(t *testing.T) {
	p := NewProvider(Config{}, slog.Default())
	src := newSnapshotSource(snapshot("v1", snapshotSettings(t)))

	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- p.Run(ctx, src) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-src.closed:
		case <-time.After(2 * time.Second):
			t.Error("source did not close")
		}
	})

	waitFor(t, "baseline application", func() bool { return p.Get().Server.Port == 8081 })

	settings := snapshotSettings(t)
	setSetting(settings, []string{"logging", "level"}, "debug")
	src.emitOnce <- snapshot("v2", settings)
	waitFor(t, "streamed snapshot", func() bool { return p.Get().Logging.Level == "debug" })

	cancel()
	select {
	case err := <-runErr:
		if err != nil {
			t.Fatalf("Run = %v, want nil on graceful stop", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop after context cancellation")
	}
	select {
	case <-src.closed:
	default:
		t.Fatal("source was not closed")
	}
}

// TestRunPropagatesInitialFailure keeps broken sources visible at startup.
// TestRunPropagatesInitialFailure 保证损坏的 Source 在启动期即可见。
func TestRunPropagatesInitialFailure(t *testing.T) {
	p := NewProvider(Config{}, slog.Default())
	src := errorSource{err: errors.New("network unreachable")}
	err := p.Run(context.Background(), src)
	if err == nil || !strings.Contains(err.Error(), "network unreachable") {
		t.Fatalf("error = %v, want an initial-load failure", err)
	}
}

// errorSource fails Initial to exercise startup error propagation.
// errorSource 让 Initial 失败，用于验证启动错误传播。
type errorSource struct{ err error }

func (s errorSource) Name() string                                { return "error" }
func (s errorSource) Initial(context.Context) (Snapshot, error)   { return Snapshot{}, s.err }
func (s errorSource) Watch(context.Context, func(Snapshot)) error { return nil }
func (s errorSource) Close() error                                { return nil }

// failingWatchSource applies a valid baseline and then loses the watch.
// failingWatchSource 应用一个合法基线，然后监听失败。
type failingWatchSource struct {
	initial Snapshot
	err     error
}

func (s failingWatchSource) Name() string { return "failing-watch" }

func (s failingWatchSource) Initial(context.Context) (Snapshot, error) { return s.initial, nil }

func (s failingWatchSource) Watch(context.Context, func(Snapshot)) error { return s.err }

func (s failingWatchSource) Close() error { return nil }

// TestRunKeepsConfigurationAfterWatchFailure proves a lost watch degrades
// instead of corrupting the running configuration.
// TestRunKeepsConfigurationAfterWatchFailure 证明监听丢失时会降级，而不会破坏
// 运行中的配置。
func TestRunKeepsConfigurationAfterWatchFailure(t *testing.T) {
	settings := snapshotSettings(t)
	setSetting(settings, []string{"logging", "level"}, "debug")
	p := NewProvider(Config{}, slog.Default())
	err := p.Run(context.Background(), failingWatchSource{initial: snapshot("v1", settings), err: errors.New("connection reset")})
	if err == nil || !strings.Contains(err.Error(), "connection reset") {
		t.Fatalf("error = %v, want the watch failure to surface", err)
	}
	if got := p.Get(); got.Logging.Level != "debug" {
		t.Fatalf("level = %q, want the validated baseline to remain active", got.Logging.Level)
	}
}

// TestRunRejectsNilSource guards the wiring contract.
// TestRunRejectsNilSource 保护接线契约。
func TestRunRejectsNilSource(t *testing.T) {
	if err := NewProvider(Config{}, slog.Default()).Run(context.Background(), nil); err == nil {
		t.Fatal("nil source accepted, want an error")
	}
}

// captureHandler records log output for assertions.
// captureHandler 记录日志输出以便断言。
type captureHandler struct {
	mu    sync.Mutex
	lines []string
}

func (h *captureHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *captureHandler) Handle(_ context.Context, record slog.Record) error {
	var line strings.Builder
	line.WriteString(record.Level.String())
	line.WriteString(" ")
	line.WriteString(record.Message)
	record.Attrs(func(attr slog.Attr) bool {
		line.WriteString(" ")
		line.WriteString(attr.Key)
		line.WriteString("=")
		line.WriteString(attr.Value.String())
		return true
	})
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lines = append(h.lines, line.String())
	return nil
}

func (h *captureHandler) WithAttrs([]slog.Attr) slog.Handler { return h }

func (h *captureHandler) WithGroup(string) slog.Handler { return h }

// output returns every captured log line.
// output 返回所有捕获的日志行。
func (h *captureHandler) output() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return strings.Join(h.lines, "\n")
}

// TestApplyAuditsChangedKeysWithoutValues keeps secrets out of the log stream.
// TestApplyAuditsChangedKeysWithoutValues 确保敏感值不会进入日志。
func TestApplyAuditsChangedKeysWithoutValues(t *testing.T) {
	handler := &captureHandler{}
	p := NewProvider(Config{}, slog.New(handler))
	if _, err := p.Apply(snapshot("v1", snapshotSettings(t))); err != nil {
		t.Fatalf("apply baseline: %v", err)
	}

	settings := snapshotSettings(t)
	setSetting(settings, []string{"database", "password"}, "environment-secret")
	if _, err := p.Apply(snapshot("v2", settings)); err != nil {
		t.Fatalf("apply password change: %v", err)
	}
	output := handler.output()
	if !strings.Contains(output, "database.password") {
		t.Fatalf("audit log missing the changed key: %s", output)
	}
	if strings.Contains(output, "environment-secret") {
		t.Fatalf("audit log leaked a configuration value: %s", output)
	}
}

// TestApplyWarnsAboutRestartRequiredChanges surfaces non-hot keys during apply.
// TestApplyWarnsAboutRestartRequiredChanges 在应用时提示非热更键需要重启。
func TestApplyWarnsAboutRestartRequiredChanges(t *testing.T) {
	handler := &captureHandler{}
	p := NewProvider(Config{}, slog.New(handler))
	if _, err := p.Apply(snapshot("v1", snapshotSettings(t))); err != nil {
		t.Fatalf("apply baseline: %v", err)
	}

	settings := snapshotSettings(t)
	setSetting(settings, []string{"cache", "host"}, "redis-internal")
	if _, err := p.Apply(snapshot("v2", settings)); err != nil {
		t.Fatalf("apply cache change: %v", err)
	}
	output := handler.output()
	if !strings.Contains(output, "require restart") || !strings.Contains(output, "cache.host") {
		t.Fatalf("missing restart warning for cache.host: %s", output)
	}
}
