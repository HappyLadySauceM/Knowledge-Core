package config

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/spf13/viper"
)

const (
	// SourceFile names the file adapter in audit logs.
	// SourceFile 是文件适配器在审计日志中的名称。
	SourceFile = "file"

	// DefaultConfigPath is the file Load reads when no explicit path is given.
	// DefaultConfigPath 是未显式指定路径时 Load 读取的配置文件。
	DefaultConfigPath = "configs/config.yaml"

	// defaultDebounce coalesces bursts of write events from editors and tooling.
	// defaultDebounce 合并编辑器与工具产生的连续写入事件。
	defaultDebounce = 300 * time.Millisecond

	// defaultPollInterval is the content-hash watchdog that survives missed file
	// events, for example after an atomic replace or a removed watch.
	// defaultPollInterval 是内容哈希看门狗周期，用于在文件事件丢失（例如原子替换
	// 或监听失效）后仍能发现变更。
	defaultPollInterval = 30 * time.Second
)

// FileSource produces configuration snapshots from a local YAML file and the
// same Viper instance used at startup, so defaults, environment variables, and
// flags keep their precedence in every snapshot.
// FileSource 从本地 YAML 文件与启动时使用的同一个 Viper 实例产出配置快照，因此
// 默认值、环境变量与命令行标志的优先级在每次快照中都会保持。
//
// Watching is implemented with fsnotify instead of viper.WatchConfig: Viper is
// not goroutine-safe, and owning the watcher keeps every reload and read on the
// Watch goroutine. Changes are detected twice over, by directory events and by
// the polling watchdog, so a missed event never freezes the configuration.
// 监听使用 fsnotify 而不是 viper.WatchConfig：Viper 并非并发安全，自行管理监听器
// 可让所有重载与读取都发生在 Watch 所在的 goroutine 上。变更同时由目录事件与轮询
// 看门狗双重检测，因此漏掉事件也不会导致配置僵死。
type FileSource struct {
	v    *viper.Viper
	path string
	log  *slog.Logger

	// Debounce coalesces write bursts; set it before Watch. Non-positive selects
	// defaultDebounce.
	// Debounce 合并连续写入；请在 Watch 之前设置。非正数时使用 defaultDebounce。
	Debounce time.Duration

	// PollInterval drives the content-hash watchdog; set it before Watch.
	// Non-positive selects defaultPollInterval.
	// PollInterval 决定内容哈希看门狗周期；请在 Watch 之前设置。
	// 非正数时使用 defaultPollInterval。
	PollInterval time.Duration

	mu      sync.Mutex
	version string

	// newWatcher is overridden by tests to simulate watcher failures.
	// newWatcher 用于测试注入，以模拟监听器创建失败。
	newWatcher func() (*fsnotify.Watcher, error)
}

// NewFileSource returns a file-backed source bound to an already configured
// Viper instance. An empty path selects DefaultConfigPath; when that file is
// absent the source reports startup settings only and disables watching,
// matching the startup fallback to defaults and the environment. An explicit
// missing path fails unless it is the startup file already selected by Viper;
// temporary removal of that file must not prevent recovery through watching.
// NewFileSource 返回绑定到已配置 Viper 实例的文件源。路径为空时使用
// DefaultConfigPath；该文件缺失时，源只上报启动配置并关闭监听，与启动时回退到
// 默认值和环境变量的行为一致。显式指定且未加载过的路径缺失会报错；启动时已选定
// 的文件暂时消失时仍保留监听，以便文件恢复后继续加载。
func NewFileSource(v *viper.Viper, path string, log *slog.Logger) (*FileSource, error) {
	if v == nil {
		return nil, errors.New("viper instance is required")
	}
	if log == nil {
		log = slog.Default()
	}
	requested := strings.TrimSpace(path)
	resolved := requested
	if resolved == "" {
		resolved = DefaultConfigPath
	}
	absolute, err := filepath.Abs(filepath.Clean(resolved))
	if err != nil {
		return nil, fmt.Errorf("resolve configuration path %q: %w", resolved, err)
	}
	source := &FileSource{v: v, log: log, Debounce: defaultDebounce, PollInterval: defaultPollInterval}

	info, statErr := os.Stat(absolute)
	if statErr != nil {
		loadedPath := ""
		if v.ConfigFileUsed() != "" {
			loadedPath, err = filepath.Abs(v.ConfigFileUsed())
			if err != nil {
				return nil, fmt.Errorf("resolve startup configuration path: %w", err)
			}
		}
		if errors.Is(statErr, os.ErrNotExist) && loadedPath == absolute {
			// Keep the startup path when an editor temporarily removes the file.
			// 编辑器暂时删除文件时仍保留启动路径。
		} else if errors.Is(statErr, os.ErrNotExist) && requested == "" {
			// Defaults and environment variables remain the only sources; no file to watch.
			// 默认值与环境变量仍是唯一来源，没有可监听的文件。
			return source, nil
		} else {
			return nil, fmt.Errorf("inspect configuration file: %w", statErr)
		}
	}
	if info != nil && info.IsDir() {
		return nil, fmt.Errorf("configuration path is a directory: %s", absolute)
	}
	source.path = absolute
	v.SetConfigFile(absolute)
	return source, nil
}

// Name reports the adapter name used in audit logs.
// Name 返回审计日志中使用的适配器名称。
func (s *FileSource) Name() string { return SourceFile }

// Initial returns the first merged snapshot for the provider baseline.
// Initial 返回供 Provider 建立基线的首个合并快照。
func (s *FileSource) Initial(_ context.Context) (Snapshot, error) {
	snap, _, err := s.load()
	return snap, err
}

// Watch streams revised snapshots until ctx is canceled. Directory events are
// debounced and the content-hash watchdog polls in parallel; reload failures
// and watcher creation failures degrade to polling instead of stopping.
// Watch 持续推送修订快照直到 ctx 取消。目录事件经过防抖处理，内容哈希看门狗并行
// 轮询；重载失败或监听器创建失败会降级为轮询而不是终止。
func (s *FileSource) Watch(ctx context.Context, notify func(Snapshot)) error {
	if s.path == "" {
		s.log.Info("configuration file watching disabled; startup configuration stays in effect", "path", DefaultConfigPath)
		<-ctx.Done()
		return ctx.Err()
	}

	debounce := s.Debounce
	if debounce <= 0 {
		debounce = defaultDebounce
	}
	pollInterval := s.PollInterval
	if pollInterval <= 0 {
		pollInterval = defaultPollInterval
	}

	watcher, watchErr := s.startWatcher()
	if watchErr != nil {
		s.log.Warn("configuration file watcher unavailable; relying on polling fallback", "path", s.path, "error", watchErr)
	} else {
		defer watcher.Close()
	}

	var eventC <-chan fsnotify.Event
	var errorC <-chan error
	if watcher != nil {
		eventC = watcher.Events
		errorC = watcher.Errors
	}

	poll := time.NewTicker(pollInterval)
	defer poll.Stop()

	// Catch edits between Initial and watcher registration before waiting for events.
	// 等待事件前追平 Initial 与监听器注册之间发生的文件修改。
	s.emit(notify)

	var timer *time.Timer
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case event, ok := <-eventC:
			if !ok {
				return errors.New("configuration file watcher stopped unexpectedly")
			}
			if !s.matches(event) {
				continue
			}
			timer = armTimer(timer, debounce)
		case err, ok := <-errorC:
			if !ok {
				errorC = nil
				continue
			}
			s.log.Warn("configuration file watcher reported an error", "path", s.path, "error", err)
		case <-timerChannel(timer):
			timer = nil
			s.emit(notify)
		case <-poll.C:
			s.emit(notify)
		}
	}
}

// Close releases nothing beyond the watcher closed by Watch; it exists to
// satisfy the Source contract.
// Close 除 Watch 已关闭的监听器外无需释放资源，仅为满足 Source 契约而存在。
func (s *FileSource) Close() error { return nil }

// load re-reads the file when present, reloads Viper on content change, and
// reports whether the content version advanced.
// load 在文件存在时重新读取，内容变化时重新加载 Viper，并报告版本是否前进。
func (s *FileSource) load() (Snapshot, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	if s.path != "" {
		body, err := os.ReadFile(s.path)
		if err != nil {
			return Snapshot{}, false, fmt.Errorf("read configuration file %q: %w", s.path, err)
		}
		version := hashContent(body)
		if version != s.version {
			// Decode the hashed bytes so a concurrent save cannot change the snapshot's content.
			// 解码计算哈希的同一份字节，避免并发保存改变快照内容。
			if err := s.v.ReadConfig(bytes.NewReader(body)); err != nil {
				return Snapshot{}, false, fmt.Errorf("reload configuration file %q: %w", s.path, err)
			}
			s.version = version
			changed = true
		}
	}
	return Snapshot{Settings: s.v.AllSettings(), Version: s.version, Source: SourceFile}, changed, nil
}

// emit reloads and forwards a snapshot when the file content actually changed.
// emit 在文件内容确实变化时重新加载并转发快照。
func (s *FileSource) emit(notify func(Snapshot)) {
	snap, changed, err := s.load()
	if err != nil {
		s.log.Warn("configuration file reload failed; keeping previous configuration", "path", s.path, "error", err)
		return
	}
	if !changed {
		return
	}
	notify(snap)
}

// startWatcher watches the parent directory so atomic replacements stay visible.
// startWatcher 监听父目录，以便原子替换也能被观察到。
func (s *FileSource) startWatcher() (*fsnotify.Watcher, error) {
	newWatcher := s.newWatcher
	if newWatcher == nil {
		newWatcher = fsnotify.NewWatcher
	}
	watcher, err := newWatcher()
	if err != nil {
		return nil, fmt.Errorf("create configuration file watcher: %w", err)
	}
	// Watching the directory keeps events flowing when the file is replaced by
	// rename (editors, ConfigMap updates) instead of rewritten in place.
	// 监听目录可在文件被 rename 替换（编辑器、ConfigMap 更新）而非原地重写时，
	// 仍然收到事件。
	if err := watcher.Add(filepath.Dir(s.path)); err != nil {
		watcher.Close()
		return nil, fmt.Errorf("watch configuration directory %q: %w", filepath.Dir(s.path), err)
	}
	return watcher, nil
}

// matches reports whether a watcher event targets the configuration file.
// matches 判断监听事件是否指向配置文件本身。
func (s *FileSource) matches(event fsnotify.Event) bool {
	return filepath.Clean(event.Name) == s.path
}

// armTimer restarts a debounce timer, draining a fired value if present.
// armTimer 重启防抖计时器，并排空已触发的时间值。
func armTimer(timer *time.Timer, delay time.Duration) *time.Timer {
	if timer == nil {
		return time.NewTimer(delay)
	}
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
	timer.Reset(delay)
	return timer
}

// timerChannel adapts a possibly absent timer to a blocking select case.
// timerChannel 将可能不存在的计时器适配为阻塞的 select 分支。
func timerChannel(timer *time.Timer) <-chan time.Time {
	if timer == nil {
		return nil
	}
	return timer.C
}

// hashContent returns the SHA-256 digest used as a snapshot version.
// hashContent 返回用作快照版本的内容 SHA-256 摘要。
func hashContent(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}
