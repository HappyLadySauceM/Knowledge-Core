package config

import "context"

// Snapshot is a fully merged raw configuration produced by one Source.
// Snapshot 是由单个 Source 产出的完全合并后的原始配置。
//
// Settings holds the flattened-value tree already resolved with the source's
// internal precedence (defaults, environment, flags, remote overrides). Version
// identifies the content (for example a file hash or a Nacos MD5) so the
// provider can deduplicate repeats; Source names the producing adapter.
// Settings 保存已在 Source 内部按其优先级（默认值、环境变量、标志、远端覆盖）
// 解析完成的原始键值树。Version 标识内容（例如文件哈希或 Nacos MD5），
// 供 Provider 去重；Source 标明产出该快照的适配器名称。
type Snapshot struct {
	Settings map[string]any `mapstructure:"-"`
	Version  string         `mapstructure:"-"`
	Source   string         `mapstructure:"-"`
}

// Source supplies configuration snapshots and streams subsequent revisions.
// Source 提供初始配置快照，并持续推送后续修订。
//
// Implementations encapsulate one transport (local file watching, a remote
// configuration center, tests). They must guarantee that Watch returns once
// ctx is canceled, and that every emitted Snapshot carries complete merged
// settings rather than a partial delta.
// 实现方封装一种传输方式（本地文件监听、远端配置中心、测试桩）。实现必须保证
// ctx 取消后 Watch 返回，且每个快照都携带完整合并后的配置而非增量。
type Source interface {
	// Name identifies the adapter in audit logs, for example "file" or "nacos".
	// Name 在审计日志中标识适配器，例如 "file" 或 "nacos"。
	Name() string

	// Initial returns the first fully merged snapshot. If it fails, Watch must
	// still support recovery when the provider has a valid boot configuration.
	// Initial 返回首个完全合并的快照；失败时，如果 Provider 已有合法启动配置，
	// Watch 仍须支持监听后续修订以恢复更新。
	Initial(ctx context.Context) (Snapshot, error)

	// Watch blocks, invoking notify for every revision, and must return after ctx
	// is canceled. Errors end the watch; the provider decides how to react.
	// Watch 阻塞运行，对每次修订调用 notify，且必须在 ctx 取消后返回。
	// 错误会终止监听，由 Provider 决定后续处理。
	Watch(ctx context.Context, notify func(Snapshot)) error

	// Close releases adapter resources; repeated calls should be safe.
	// Close 释放适配器资源；重复调用应当安全。
	Close() error
}
