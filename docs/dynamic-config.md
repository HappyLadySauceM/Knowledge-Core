# 动态配置与服务注册说明

本文件说明 Knowledge-Core 的动态配置框架：当前已落地的文件热更新能力，以及将来接入 Nacos 集群时需要实现的适配器契约。当前阶段**不引入 nacos-sdk-go、不连接任何 Nacos 集群**，但全部扩展点已经预留。

## 分层与职责

```mermaid
flowchart LR
    F[configs/config.yaml] --> FS[FileSource 适配器]
    FS -->|Snapshot| P[Provider 核心层]
    P -->|解码/校验失败| K[保留旧配置 + 告警日志]
    P -->|成功| A[atomic.Value 原子替换]
    A -->|OnChange 订阅| L[logging.LevelVar 调级]
    A --> G[Provider.Get 消费方]
    A --> W[重启型字段变更告警]
    N[Nacos Source 预留] -.实现同一接口.-> P
    R[Registry 接口 / NoopRegistry] -.实现同一接口.-> NC[Nacos Registry 预留]
```

| 层 | 位置 | 职责 | 输入 | 输出 |
| --- | --- | --- | --- | --- |
| 抽象层 | `pkg/config/source.go` | 定义 `Snapshot` 与 `Source` 契约 | — | 接口 |
| 核心层 | `pkg/config/provider.go` | 解码、校验、原子替换、订阅分发、重启项 diff | `Snapshot` | `Config`、变更键 |
| 适配层 | `pkg/config/filesource.go` | 本地文件监听 + 防抖 + 轮询看门狗 | viper 实例、路径 | `Snapshot` 流 |
| 预留适配层 | `pkg/config/nacossource.go`（未实现） | Nacos 长轮询、快照落盘 | dataId/group/命名空间 | `Snapshot` 流 |
| 注册预留 | `pkg/registry` | `Registry` 接口与 `NoopRegistry` 默认实现 | `Registration` | `Instance` 列表 |
| 组装层 | `cmd/app/api.go` | 启动期装配 Provider、启动监听、订阅日志级别 | `runtime` | 运行中的服务 |

业务代码只依赖 `Provider`（`Get`/`OnChange`）与 `Registry` 接口；新增配置源不会改动路由、中间件与处理器。

## 当前能力

- 修改 `configs/config.yaml` 后无需重启即可生效的键由 `config.HotReloadKeys` 白名单控制，当前仅 `logging.level`。
- 其余字段（服务地址/端口、数据库、缓存、超时、限流、observability 全部字段）属于**重启型字段**：运行时变更会被 `RestartRequiredFields` 识别并输出 `configuration changes require restart to take effect` 告警，进程继续使用启动值。
- 所有变更写入审计日志，只记录键名，不记录取值，避免密码等敏感信息泄漏。
- 默认配置文件缺失时回退到默认值与环境变量（`configs/config.yaml` 不存在则不监听）；显式 `--config` 路径错误仍然快速失败。

## 已落地的降级策略

| 场景 | 行为 |
| --- | --- |
| 快照解码或校验失败 | 返回错误、保留旧配置、记录告警日志，监听不中断 |
| YAML 语法错误 | 文件源跳过本次重载并告警，修复后自动恢复 |
| 配置文件被删除 | 读取失败即跳过，文件恢复后继续生效 |
| fsnotify 事件丢失（原子替换、rename） | 监听父目录 + 30 秒内容哈希轮询看门狗双保险 |
| 监听器创建失败 | 降级为纯轮询，动态更新仍然可用 |
| `Watch` 返回错误 | `Run` 返回错误，组装层记录告警并以最后一份有效配置继续服务 |
| 订阅回调 panic | 逐个回调 recover 隔离，不影响其他订阅者与进程 |
| 重复快照 | 同 `Version` 或内容完全一致时直接丢弃 |

## 热更白名单扩展流程

1. 在 `pkg/config/provider.go` 的 `HotReloadKeys` 中加入点分键名（例如 `swagger.enabled`）。
2. 在 `cmd/app/api.go` 的 `watchConfiguration` 中新增订阅，把新值真正应用到运行中的组件（例如动态注册/摘除路由、更新限流阈值）。
3. 为该键补充测试：变更生效、非法值保留旧值。
4. 未接实时消费方的键**不得**加入白名单，否则会产生“配置显示已更新但实际未生效”的假象。

## Nacos 配置源适配契约

新建 `pkg/config/nacossource.go` 实现 `config.Source`，核心层与 `cmd/app` 无需改动：

```go
type Source interface {
    Name() string                                          // 返回 "nacos"
    Initial(ctx context.Context) (Snapshot, error)
    Watch(ctx context.Context, notify func(Snapshot)) error
    Close() error
}
```

约定：

- **标识**：`dataId` 建议 `{service}-{profile}.yaml`，`group` 默认 `DEFAULT_GROUP`，命名空间与鉴权通过环境变量注入（例如 `KNOWLEDGE_CORE_NACOS_*`），不得写入仓库。
- **版本**：`Snapshot.Version` 使用 Nacos 返回的 `md5`，供 Provider 去重与审计。
- **优先级**：`flags > env > Nacos > 本地文件 > defaults`。实现方式：构造独立 viper 实例 → 绑定与启动期相同的 defaults/env/flags → 将「本地文件内容 + 远端内容（远端覆盖同名键）」合成一份配置后载入，从而让 env 与 flag 始终位于远端之上。
- **长轮询**：`Watch` 使用 Nacos 的长轮询/监听回调，收到变更即合成新快照并调用 `notify`；`ctx` 取消后必须返回。
- **启动兜底**：远端不可用时按「本地快照 → 本地文件 → 仅默认值/环境变量」顺序降级，并在 `Initial` 的日志中说明降级来源；远端恢复后自动追平。
- **快照落盘**：每次成功应用后写入本地快照文件（建议 `.nacos-snapshot/`，并加入 `.gitignore`），保证 Nacos 与进程同时冷启动时仍有配置可用。
- **合并策略**：远端返回完整配置而非增量；缺失的键回退到本地文件与默认值，不得把缺失解读为清空。

## Nacos 服务注册与发现适配契约

新建 `pkg/registry/nacos.go` 实现 `registry.Registry`：

```go
type Registry interface {
    Register(ctx context.Context, reg Registration) error
    Deregister(ctx context.Context, instanceID string) error
    Watch(ctx context.Context, service string, notify func([]Instance)) error
    Close() error
}
```

约定：

- `Register` 发布实例并按 `Registration.TTL` 续约心跳，健康检查路径使用 `/readyz`。
- `Deregister` 在优雅关闭时调用，失败不得阻塞进程退出。
- `Watch` 订阅服务实例变更并回调完整实例列表，`ctx` 取消后返回。
- 当前默认装配 `NoopRegistry`：只做本地校验，不发布实例。

## 已知限制

- `gin.SetMode` 是进程级状态，运行期并发修改不安全，因此 gin 模式固定在启动期，由 `logging.level` 决定；`slog` 级别本身可以热更新。
- `Provider.Get()` 返回配置值，其中切片字段（如 `server.trusted-proxies`）与快照共享底层数组，调用方必须视为只读。
- 连接池大小、数据库与缓存地址即便技术上支持运行时调整，当前实现仍在启动期固化，因此继续归类为重启型字段。
