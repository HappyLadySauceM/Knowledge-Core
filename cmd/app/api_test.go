package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/viper"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/logging"
	pkgoptions "github.com/HappyLadySauceM/Knowledge-Core/pkg/options"
)

// logBuffer synchronizes writes from logging and reads from test assertions.
// logBuffer 同步日志写入与测试断言读取。
type logBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *logBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(data)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

// TestWatchConfigurationReloadsLoggingLevel proves the end-to-end hot reload
// path: a file edit changes the live log level without a restart, while
// restart-required keys are only reported.
// TestWatchConfigurationReloadsLoggingLevel 验证端到端热更路径：修改文件即可改变
// 运行中的日志级别且无需重启，而重启型字段只会被提示。
func TestWatchConfigurationReloadsLoggingLevel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	body := "server:\n  port: 8181\nlogging:\n  level: info\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	server := pkgoptions.NewServerOptions()
	database := pkgoptions.NewPostgreSQLOptions()
	cache := pkgoptions.NewRedisOptions()
	loggingOptions := pkgoptions.NewLoggingOptions()
	swagger := pkgoptions.NewSwaggerOptions()
	settings := viper.New()
	for _, bind := range []func(*viper.Viper) error{
		server.BindViper, database.BindViper, cache.BindViper, loggingOptions.BindViper, swagger.BindViper,
	} {
		if err := bind(settings); err != nil {
			t.Fatalf("bind defaults: %v", err)
		}
	}
	media := pkgoptions.NewMediaOptions()
	if err := media.BindViper(settings); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(settings, path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	var output logBuffer
	log, levels, err := logging.New(cfg.Logging.Level, &output)
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	rt := runtime{config: cfg, settings: settings, path: path, log: log, levels: levels}

	stop := rt.watchConfiguration(context.Background())
	defer stop()
	waitForOutput(t, &output, "configuration baseline loaded")

	log.Debug("before hot reload")
	if strings.Contains(output.String(), "before hot reload") {
		t.Fatalf("debug record escaped info-level filtering: %s", output.String())
	}

	if err := os.WriteFile(path, []byte("server:\n  port: 8181\nlogging:\n  level: debug\n"), 0o600); err != nil {
		t.Fatalf("rewrite config: %v", err)
	}
	waitForOutput(t, &output, "logging level updated")
	log.Debug("after hot reload")
	if !strings.Contains(output.String(), "after hot reload") {
		t.Fatalf("log level did not change without a restart: %s", output.String())
	}

	if err := os.WriteFile(path, []byte("server:\n  port: 8181\ncache:\n  host: redis-internal\nlogging:\n  level: debug\n"), 0o600); err != nil {
		t.Fatalf("rewrite config: %v", err)
	}
	waitForOutput(t, &output, `"keys":["cache.host"]`)
	if rt.config.Cache.Host == "redis-internal" {
		t.Fatal("startup configuration was mutated by a restart-required change")
	}
	stop()
	stop()
	if strings.Contains(output.String(), "configuration watching stopped") {
		t.Fatalf("normal cancellation reported as a failure: %s", output.String())
	}
}

// waitForOutput polls the log buffer until it contains text.
// waitForOutput 轮询日志缓冲区直到包含指定文本。
func waitForOutput(t *testing.T, output *logBuffer, text string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(output.String(), text) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("log output never contained %q: %s", text, output.String())
}

// TestWatchConfigurationToleratesMissingSource keeps startup working when the
// configuration file cannot be watched.
// TestWatchConfigurationToleratesMissingSource 保证配置文件无法监听时启动仍然可用。
func TestWatchConfigurationToleratesMissingSource(t *testing.T) {
	server := pkgoptions.NewServerOptions()
	database := pkgoptions.NewPostgreSQLOptions()
	cache := pkgoptions.NewRedisOptions()
	loggingOptions := pkgoptions.NewLoggingOptions()
	swagger := pkgoptions.NewSwaggerOptions()
	settings := viper.New()
	for _, bind := range []func(*viper.Viper) error{
		server.BindViper, database.BindViper, cache.BindViper, loggingOptions.BindViper, swagger.BindViper,
	} {
		if err := bind(settings); err != nil {
			t.Fatalf("bind defaults: %v", err)
		}
	}
	media := pkgoptions.NewMediaOptions()
	if err := media.BindViper(settings); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(settings, "")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	var output logBuffer
	log, levels, err := logging.New(cfg.Logging.Level, &output)
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	rt := runtime{config: cfg, settings: settings, path: filepath.Join(t.TempDir(), "absent.yaml"), log: log, levels: levels}

	stop := rt.watchConfiguration(context.Background())
	stop()
	stop()
	if !strings.Contains(output.String(), "watching disabled") {
		t.Fatalf("missing source was not reported: %s", output.String())
	}
}

// TestWatchConfigurationReportsExitImmediately verifies errors before stopping.
// TestWatchConfigurationReportsExitImmediately 验证停止监听前就已报告退出错误。
func TestWatchConfigurationReportsExitImmediately(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("logging:\n  level: invalid\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var output logBuffer
	log, levels, err := logging.New("info", &output)
	if err != nil {
		t.Fatal(err)
	}
	rt := runtime{settings: viper.New(), path: path, log: log, levels: levels}
	stop := rt.watchConfiguration(context.Background())
	defer stop()
	waitForOutput(t, &output, "configuration watching stopped")
	stop()
	stop()
	if count := strings.Count(output.String(), "configuration watching stopped"); count != 1 {
		t.Fatalf("exit warnings = %d, want 1", count)
	}
}
