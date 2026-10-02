package config

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// discardLogger keeps test output clean.
// discardLogger 保持测试输出干净。
func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// writeConfig writes a configuration body to path.
// writeConfig 将配置内容写入指定路径。
func writeConfig(t *testing.T, path string, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write config %s: %v", path, err)
	}
}

// baseConfig returns a minimal valid configuration body.
// baseConfig 返回最小的合法配置内容。
func baseConfig(level string) string {
	return "server:\n  port: 8181\nlogging:\n  level: " + level + "\n"
}

// newTestFileSource builds a source over a temporary file with fast test timings.
// newTestFileSource 基于临时文件构建具备快速测试节奏的源。
func newTestFileSource(t *testing.T, path string) (*FileSource, *viper.Viper) {
	t.Helper()
	v := configuredViper(t)
	source, err := NewFileSource(v, path, discardLogger())
	if err != nil {
		t.Fatalf("create file source: %v", err)
	}
	source.Debounce = 20 * time.Millisecond
	source.PollInterval = 50 * time.Millisecond
	return source, v
}

// startFileProvider waits for the watch to finish during test cleanup.
// startFileProvider 在测试清理时等待监听结束。
func startFileProvider(t *testing.T, provider *Provider, source *FileSource) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan error, 1)
	go func() { finished <- provider.Run(ctx, source) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-finished:
			if err != nil {
				t.Errorf("Run: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Error("configuration watch did not stop")
		}
	})
}

// TestFileSourceInitialDecodesFileAndDefaults verifies the baseline snapshot
// carries file values and typed defaults.
// TestFileSourceInitialDecodesFileAndDefaults 验证基线快照包含文件值与类型化默认值。
func TestFileSourceInitialDecodesFileAndDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	writeConfig(t, path, baseConfig("debug"))
	source, _ := newTestFileSource(t, path)

	snap, err := source.Initial(context.Background())
	if err != nil {
		t.Fatalf("initial snapshot: %v", err)
	}
	if snap.Source != SourceFile || snap.Version == "" {
		t.Fatalf("snapshot = %+v, want file source with a content version", snap)
	}
	provider := NewProvider(Config{}, discardLogger())
	if _, err := provider.Apply(snap); err != nil {
		t.Fatalf("apply snapshot: %v", err)
	}
	if got := provider.Get(); got.Server.Port != 8181 || got.Logging.Level != "debug" {
		t.Fatalf("port=%d level=%q, want file values 8181/debug", got.Server.Port, got.Logging.Level)
	}
	if got := provider.Get(); got.Cache.Port <= 0 {
		t.Fatalf("default cache port missing from snapshot: %d", got.Cache.Port)
	}
}

// TestFileSourceHashesDecodedBytes checks that the snapshot belongs to the source's file,
// even when Viper's configured filename differs, without rereading through Viper.
// TestFileSourceHashesDecodedBytes 验证快照来自源文件，即使 Viper 的文件名不同，
// 也不会通过 Viper 再次读取而导致哈希与内容不一致。
func TestFileSourceHashesDecodedBytes(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "config.yaml")
	otherPath := filepath.Join(root, "other.yaml")
	body := baseConfig("debug")
	writeConfig(t, path, body)
	writeConfig(t, otherPath, baseConfig("warn"))
	source, v := newTestFileSource(t, path)
	v.SetConfigFile(otherPath)
	snap, err := source.Initial(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := decodeSnapshot(snap.Settings)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Version != hashContent([]byte(body)) || cfg.Logging.Level != "debug" {
		t.Fatalf("snapshot version=%s level=%s does not describe the source file", snap.Version, cfg.Logging.Level)
	}
}

// TestFileSourceCatchesEditsBeforeWatch covers updates made before watcher registration.
// TestFileSourceCatchesEditsBeforeWatch 覆盖监听器注册前发生的配置修改。
func TestFileSourceCatchesEditsBeforeWatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	writeConfig(t, path, baseConfig("info"))
	source, _ := newTestFileSource(t, path)
	source.PollInterval = time.Hour
	if _, err := source.Initial(context.Background()); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, path, baseConfig("debug"))
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan error, 1)
	updates := make(chan Snapshot, 1)
	go func() { finished <- source.Watch(ctx, func(snap Snapshot) { updates <- snap }) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-finished:
			if err != nil && !errors.Is(err, context.Canceled) {
				t.Errorf("watch: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Error("watch did not stop")
		}
	})
	select {
	case snap := <-updates:
		cfg, err := decodeSnapshot(snap.Settings)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Logging.Level != "debug" {
			t.Fatalf("level = %s, want debug", cfg.Logging.Level)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("edit before Watch was lost until the next poll")
	}
}

// TestFileSourceInitialKeepsEnvironmentPrecedence guards against losing env
// and flag overrides when the same Viper instance is watched.
// TestFileSourceInitialKeepsEnvironmentPrecedence 防止复用同一 Viper 实例时丢失
// 环境变量与标志的覆盖优先级。
func TestFileSourceInitialKeepsEnvironmentPrecedence(t *testing.T) {
	t.Setenv("KNOWLEDGE_CORE_SERVER_PORT", "8282")
	path := filepath.Join(t.TempDir(), "config.yaml")
	writeConfig(t, path, "server:\n  port: 8181\n")
	source, v := newTestFileSource(t, path)
	if _, err := Load(v, path); err != nil {
		t.Fatalf("load config: %v", err)
	}

	snap, err := source.Initial(context.Background())
	if err != nil {
		t.Fatalf("initial snapshot: %v", err)
	}
	provider := NewProvider(Config{}, discardLogger())
	if _, err := provider.Apply(snap); err != nil {
		t.Fatalf("apply snapshot: %v", err)
	}
	if got := provider.Get(); got.Server.Port != 8282 {
		t.Fatalf("port = %d, want environment override 8282", got.Server.Port)
	}
}

// TestFileSourceWatchAppliesFileChange covers detection, delivery, and the
// provider end-to-end update path.
// TestFileSourceWatchAppliesFileChange 覆盖检测、投递以及 Provider 端到端更新路径。
func TestFileSourceWatchAppliesFileChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	writeConfig(t, path, baseConfig("info"))
	source, _ := newTestFileSource(t, path)
	provider := NewProvider(Config{}, discardLogger())

	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runErr <- provider.Run(ctx, source)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("watch did not stop")
		}
	})

	waitFor(t, "baseline configuration", func() bool { return provider.Get().Server.Port == 8181 })

	writeConfig(t, path, baseConfig("warn"))
	waitFor(t, "hot-reloaded logging level", func() bool { return provider.Get().Logging.Level == "warn" })

	cancel()
	select {
	case err := <-runErr:
		if err != nil {
			t.Fatalf("Run = %v, want nil on graceful stop", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop after cancellation")
	}
}

// TestFileSourceDebouncesWriteBurst prevents one save from flooding updates.
// TestFileSourceDebouncesWriteBurst 防止一次保存产生事件风暴。
func TestFileSourceDebouncesWriteBurst(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	writeConfig(t, path, baseConfig("info"))
	source, _ := newTestFileSource(t, path)
	source.Debounce = 200 * time.Millisecond
	source.PollInterval = time.Hour
	if _, err := source.Initial(context.Background()); err != nil {
		t.Fatalf("initial snapshot: %v", err)
	}
	// A startup catch-up delivery confirms Watch has registered the file watcher.
	// 启动追平快照的投递确认 Watch 已完成文件监听器注册。
	writeConfig(t, path, baseConfig("warn"))

	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan error, 1)
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-finished:
			if err != nil && !errors.Is(err, context.Canceled) {
				t.Errorf("watch: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Error("watch did not stop")
		}
	})
	deliveries := make(chan Snapshot, 16)
	go func() {
		finished <- source.Watch(ctx, func(snap Snapshot) { deliveries <- snap })
	}()

	select {
	case snap := <-deliveries:
		if got := snap.Settings["logging"].(map[string]any)["level"]; got != "warn" {
			t.Fatalf("startup snapshot level = %v, want warn", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("watch did not deliver startup catch-up snapshot")
	}
	for i := range 5 {
		writeConfig(t, path, baseConfig([]string{"debug", "info", "warn", "error", "debug"}[i]))
		time.Sleep(5 * time.Millisecond)
	}
	select {
	case snap := <-deliveries:
		if got := snap.Settings["logging"].(map[string]any)["level"]; got != "debug" {
			t.Fatalf("debounced snapshot level = %v, want final value debug", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("file events did not deliver the final snapshot")
	}
	select {
	case <-deliveries:
		t.Fatal("write burst delivered more than one snapshot")
	case <-time.After(2 * source.Debounce):
	}
}

// TestFileSourcePollFallbackDetectsChange proves updates still arrive when the
// file watcher cannot be created.
// TestFileSourcePollFallbackDetectsChange 证明监听器创建失败时更新仍能到达。
func TestFileSourcePollFallbackDetectsChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	writeConfig(t, path, baseConfig("info"))
	source, _ := newTestFileSource(t, path)
	source.newWatcher = func() (*fsnotify.Watcher, error) { return nil, errors.New("watcher unavailable") }

	provider := NewProvider(Config{}, discardLogger())
	startFileProvider(t, provider, source)

	waitFor(t, "baseline configuration", func() bool { return provider.Get().Server.Port == 8181 })
	writeConfig(t, path, baseConfig("error"))
	waitFor(t, "polled configuration change", func() bool { return provider.Get().Logging.Level == "error" })
}

// TestFileSourceMissingDefaultDisablesWatching keeps the startup fallback intact.
// TestFileSourceMissingDefaultDisablesWatching 保持启动兜底行为不变。
func TestFileSourceMissingDefaultDisablesWatching(t *testing.T) {
	t.Chdir(t.TempDir())
	v := configuredViper(t)
	if _, err := Load(v, ""); err != nil {
		t.Fatalf("load default config: %v", err)
	}
	source, err := NewFileSource(v, "", discardLogger())
	if err != nil {
		t.Fatalf("create file source: %v", err)
	}
	snap, err := source.Initial(context.Background())
	if err != nil {
		t.Fatalf("initial snapshot: %v", err)
	}
	if snap.Version != "" {
		t.Fatalf("version = %q, want empty without a file", snap.Version)
	}
	provider := NewProvider(Config{}, discardLogger())
	if _, err := provider.Apply(snap); err != nil {
		t.Fatalf("apply snapshot: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := source.Watch(ctx, func(Snapshot) { t.Error("unexpected snapshot without a file") }); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Watch = %v, want it to block until the deadline", err)
	}
}

// TestFileSourceExplicitMissingPathFails surfaces deployment mistakes early.
// TestFileSourceExplicitMissingPathFails 让部署错误尽早暴露。
func TestFileSourceExplicitMissingPathFails(t *testing.T) {
	v := configuredViper(t)
	if _, err := NewFileSource(v, filepath.Join(t.TempDir(), "absent.yaml"), discardLogger()); err == nil {
		t.Fatal("missing explicit path accepted, want an error")
	}
}

// TestFileSourceBrokenFileKeepsPreviousConfiguration verifies a bad edit cannot
// break a running process and that recovery follows once the file is fixed.
// TestFileSourceBrokenFileKeepsPreviousConfiguration 验证错误修改不会破坏运行中的
// 进程，且文件修复后仍能恢复更新。
func TestFileSourceBrokenFileKeepsPreviousConfiguration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	writeConfig(t, path, baseConfig("info"))
	source, _ := newTestFileSource(t, path)
	provider := NewProvider(Config{}, discardLogger())
	startFileProvider(t, provider, source)
	waitFor(t, "baseline configuration", func() bool { return provider.Get().Server.Port == 8181 })

	writeConfig(t, path, "server:\n  port: [broken\n")
	time.Sleep(200 * time.Millisecond)
	if got := provider.Get(); got.Server.Port != 8181 {
		t.Fatalf("port = %d, want previous value 8181 after a broken edit", got.Server.Port)
	}

	writeConfig(t, path, baseConfig("error"))
	waitFor(t, "recovery after fixing the file", func() bool { return provider.Get().Logging.Level == "error" })
}

// TestFileSourceRecoversStartupEdits verifies failed baselines and temporarily removed files recover.
// TestFileSourceRecoversStartupEdits 验证基线失败与文件暂时删除后可以恢复。
func TestFileSourceRecoversStartupEdits(t *testing.T) {
	for _, edit := range []string{"syntax", "validate", "delete-explicit", "delete-default"} {
		t.Run(edit, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "config.yaml")
			requested := path
			if edit == "delete-default" {
				t.Chdir(root)
				if err := os.Mkdir("configs", 0o700); err != nil {
					t.Fatal(err)
				}
				path = filepath.Join(root, DefaultConfigPath)
				requested = ""
			}
			writeConfig(t, path, baseConfig("info"))
			v := configuredViper(t)
			boot, err := Load(v, requested)
			if err != nil {
				t.Fatal(err)
			}
			switch edit {
			case "syntax":
				writeConfig(t, path, "logging:\n  level: [broken\n")
			case "validate":
				writeConfig(t, path, baseConfig("invalid"))
			default:
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			handler := &captureHandler{}
			log := slog.New(handler)
			source, err := NewFileSource(v, requested, log)
			if err != nil {
				t.Fatalf("create source after edit: %v", err)
			}
			source.Debounce = 20 * time.Millisecond
			source.PollInterval = 50 * time.Millisecond
			provider := NewProvider(boot, log)
			startFileProvider(t, provider, source)
			waitFor(t, "initial failure", func() bool { return strings.Contains(handler.output(), "continuing to watch") })
			if provider.Get().Logging.Level != "info" {
				t.Fatal("invalid baseline replaced startup level")
			}
			writeConfig(t, path, baseConfig("debug"))
			waitFor(t, "recovered file", func() bool { return provider.Get().Logging.Level == "debug" })
		})
	}
}

// TestFileSourceReloadKeepsOverrides verifies flag and environment precedence after edits.
// TestFileSourceReloadKeepsOverrides 验证文件修改后仍保持标志和环境变量的优先级。
func TestFileSourceReloadKeepsOverrides(t *testing.T) {
	t.Setenv("KNOWLEDGE_CORE_SERVER_PORT", "8282")
	t.Setenv("KNOWLEDGE_CORE_LOGGING_LEVEL", "warn")
	path := filepath.Join(t.TempDir(), "config.yaml")
	writeConfig(t, path, baseConfig("info"))
	source, v := newTestFileSource(t, path)
	flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
	flags.String("log-level", "info", "log level")
	if err := flags.Set("log-level", "debug"); err != nil {
		t.Fatal(err)
	}
	if err := v.BindPFlag("logging.level", flags.Lookup("log-level")); err != nil {
		t.Fatal(err)
	}
	boot, err := Load(v, path)
	if err != nil {
		t.Fatal(err)
	}
	handler := &captureHandler{}
	provider := NewProvider(boot, slog.New(handler))
	startFileProvider(t, provider, source)
	waitFor(t, "baseline", func() bool { return strings.Contains(handler.output(), "baseline loaded") })
	writeConfig(t, path, "server:\n  port: 8182\nlogging:\n  level: error\nswagger:\n  enabled: false\n")
	waitFor(t, "file update", func() bool { return !provider.Get().Swagger.Enabled })
	if cfg := provider.Get(); cfg.Logging.Level != "debug" || cfg.Server.Port != 8282 {
		t.Fatalf("overrides lost after reload: level=%s port=%d", cfg.Logging.Level, cfg.Server.Port)
	}
}
