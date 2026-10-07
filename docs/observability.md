# 可观测性接入与验收

应用向另一集群既有 Collector 推送 OTLP HTTP/protobuf 三类信号，不部署观测平台或修改现有集群。本次移除通知专属监听器，`notification.metrics-listen-address` 和对应 flag 不再可用。技术包在 `pkg`，装配与生命周期在 `cmd/app`，业务上下文保留 `internal`。

## 数据流与边界

```mermaid
flowchart LR
  HTTP[HTTP W3C server span] --> APP[应用用例 span]
  APP --> DB[PostgreSQL / Redis client span]
  APP --> GH[GitHub HTTP client span]
  APP --> ENQUEUE[事务邮件 producer span]
  ENQUEUE --> OUTBOX[(outbox: W3C 来源)]
  OUTBOX -. Span Link .-> WORKER[每次尝试的新 consumer trace]
  WORKER --> SMTP[SMTP client span]
  LOG[slog JSON + 上下文关联] --> OTLP[非阻塞 OTLP HTTP/protobuf]
  HTTP --> OTLP
  APP --> OTLP
  WORKER --> OTLP
  OTLP --> COLLECTOR[既有 Collector]
  COLLECTOR --> PROM[Prometheus]
  COLLECTOR --> LOKI[Loki]
  COLLECTOR --> TEMPO[Tempo]
  PROM --> GRAFANA[Grafana]
  LOKI --> GRAFANA
  TEMPO --> GRAFANA
```

官方 TraceContext 传播器读取 traceparent/tracestate，合法父级继续追踪，缺失或无效时创建新 trace。不会提取或注入 baggage。请求标识单独校验，响应包含 X-Request-ID 和 X-Trace-ID；无完整请求头、Cookie、令牌、正文或 SQL/Redis 参数的采集。用例端口只含标准库 context/error，领域模型不含 SDK 或追踪元数据。

迁移 `platform/006_observability.sql` 为 email_outbox 增加 traceparent/tracestate/request_id，为 audit_events 增加 trace_id/span_id。producer span 在业务事务中保存来源；worker 每次尝试用新的 trace 与 producer 建立 Link，并记录任务 ID、尝试代次与 source_trace_id。旧任务默认空字段，依然处理。确认与重试使用 WithoutCancel 保留关联，并限制独立操作期限；SMTP span 只表达服务器接受或拒绝。SMTP 接受后数据库确认失败仍可能重发，保持至少一次语义。

## 应用配置

默认导出关闭；关闭时仍生成 trace/span ID 供本地日志关联，但不采集或导出。启用时配置 service-name、environment、otlp-endpoint；根 trace 默认采样率 1，支持 sample-ratio 0–1，遵循父级采样决定。服务版本来自构建版本，实例 ID 每次启动生成。

配置示例在 [config-example.yaml](../configs/config-example.yaml)。所有 observability 字段变更都需重启；logging.level 继续热更新。主要环境变量如下：

| 环境变量（统一前缀 KNOWLEDGE_CORE_OBSERVABILITY_） | 含义 |
| --- | --- |
| ENABLED | true/false，默认 false |
| SERVICE_NAME / ENVIRONMENT | 服务与环境标识 |
| OTLP_ENDPOINT | Collector 基础地址，例如 https://collector.example.com:4318；不含 /v1/traces |
| CA_FILE | 可选受信 CA PEM 文件 |
| CERT_FILE / KEY_FILE | 可选 mTLS 客户端证书与挂载私钥，必须同时配置 |
| SAMPLE_RATIO | 根 trace 采样率，默认 1 |
| OTLP_HEADERS | 仅环境变量，逗号分隔 name=percent-encoded-value；值中的逗号和加号必须转义 |

HTTP/protobuf 请求分别追加 `/v1/traces`、`/v1/metrics`、`/v1/logs`；网关路径前缀允许保留。远端必须 HTTPS，证书验证不可关闭，只有回环 HTTP 用于本地测试。鉴权头不写 YAML、flag 或日志，私钥内容仅由密钥文件提供。跨集群 DNS、路由、出口策略、TLS/mTLS、网关鉴权和租户配置由部署环境注入。

三类信号共享 service.name/service.version/deployment.environment.name/service.instance.id 资源。指标每 15 秒导出；日志和 trace 分别使用容量 2048、批次 512 的非阻塞队列，间隔 5 秒，导出超时 5 秒。队列满时丢弃遥测并限频记录本地诊断，Collector 不可用不会阻塞请求、改变事务提交或业务 readiness。SDK 错误仅本地输出，不能再次进入日志导出。停机依次排空 HTTP、结束 worker、关闭连接池、有界刷新并关闭 provider；进程崩溃、导出失败或队列满可丢失遥测，遥测不是审计持久化的替代品。

## 平台配置参考

[Collector 三条 pipeline](../configs/observability/collector-example.yaml) 是既有 contrib Collector 的合并参考。接收器 HTTP 示例应位于已有鉴权 TLS 网关之后；也可由部署人员配置 receiver TLS/auth extension。下游地址使用部署环境变量，凭据通过既有认证扩展或 secret 注入。Prometheus remote write 接收能力需平台开启；Loki 的 OTLP 基础地址应以 `/otlp` 结尾。参考配置已使用 contrib Collector 0.161.0 的 validate 命令校验，不执行部署；合并时仍须按既有 Collector 版本校验组件配置。

[Loki limits 参考](../configs/observability/loki-limits-example.yaml) 仅把服务名和环境提升为索引标签；trace/span/request/task/instance 标识保留为结构化元数据。需要兼容结构化元数据的存储 schema。应用保留 JSON stdout 以便本地诊断；平台启用 OTLP 日志后，应排除此应用的 stdout 采集，避免同一记录重复写入 Loki。[Loki 官方 OTLP 说明](https://grafana.com/docs/loki/latest/send-data/otel/)。

[Grafana 数据源参考](../configs/observability/grafana-datasources-example.yaml) 为 Loki 的 trace_id/source_trace_id 提供 Tempo 内部链接，为 Prometheus exemplar 提供追踪跳转，并为 Tempo 配置日志查询。合并时必须换为既有数据源 UID。OTLP 日志正文是消息字符串，关联字段在结构化元数据中；LogQL 按字段过滤，不需要 `| json` 解析正文。Grafana 的 Label derived field 支持匹配结构化元数据。[Grafana 官方说明](https://grafana.com/docs/grafana/latest/datasources/loki/configure/)。

示例查询：

```logql
{service_name="knowledge-core", deployment_environment_name="production"} | trace_id="<trace-id>"
{service_name="knowledge-core"} | source_trace_id="<enqueue-trace-id>"
{service_name="knowledge-core"} | request_id="<request-id>"
```

## 指标与仪表盘

Collector 采用 UnderscoreEscapingWithSuffixes 名称转换。下表为该策略下的预期名称；部署版本须实际核对。Prometheus remote write 可将资源 service.name/service.instance.id 转换为 job/instance，用于实例区分；请求、用户、组织、任务、trace 标识不进入指标维度。不要启用全资源属性转指标标签。exemplar 内的 trace_id/span_id 不属于时间序列标签。[官方转换配置](https://github.com/open-telemetry/opentelemetry-collector-contrib/tree/main/exporter/prometheusremotewriteexporter)。

| OTel instrument | Prometheus 名称 | 维度 |
| --- | --- | --- |
| knowledge_core_http_requests | knowledge_core_http_requests_total | method/route/status |
| knowledge_core_http_request_duration (s) | knowledge_core_http_request_duration_seconds_bucket/sum/count | method/route/status，bucket 的 le |
| knowledge_core_http_requests_in_flight | knowledge_core_http_requests_in_flight | 无 |
| knowledge_core_db_pool_connections | knowledge_core_db_pool_connections | state=in_use/idle |
| knowledge_core_db_pool_waits | knowledge_core_db_pool_waits_total | 无 |
| knowledge_core_temporary_state_operations | knowledge_core_temporary_state_operations_total | backend/operation/outcome |
| knowledge_core_temporary_state_entries | 同名 | backend=memory |
| knowledge_core_temporary_state_capacity | 同名 | backend=memory |
| knowledge_core_notification_delivery_attempts | knowledge_core_notification_delivery_attempts_total | outcome=success/failure |
| knowledge_core_notification_terminal_failures | knowledge_core_notification_terminal_failures_total | 无 |
| knowledge_core_notification_outbox_stats_refresh_failures | knowledge_core_notification_outbox_stats_refresh_failures_total | 无 |
| knowledge_core_notification_outbox_messages | 同名 | state=pending/sending/failed |
| knowledge_core_notification_outbox_oldest_pending_age (s) | knowledge_core_notification_outbox_oldest_pending_age_seconds | 无 |
| knowledge_core_notification_outbox_stats_last_success_timestamp (s) | knowledge_core_notification_outbox_stats_last_success_timestamp_seconds | 无 |

HTTP route 使用路由模板，未匹配归为 unmatched；未知 method 归为 OTHER。通知快照每 30 秒刷新，首次成功前不报告队列 gauge，失败时保留最后成功快照并增加失败计数。数据库连接池指标仅读取 Stats，不执行额外查询。告警示例见[通知手册](notification-operations.md)。仪表盘查询起点：

```promql
sum by (route) (rate(knowledge_core_http_requests_total[5m]))
histogram_quantile(0.95, sum by (le, route) (rate(knowledge_core_http_request_duration_seconds_bucket[5m])))
sum(rate(knowledge_core_http_requests_total{status=~"5.."}[5m])) / clamp_min(sum(rate(knowledge_core_http_requests_total[5m])), 0.001)
sum(knowledge_core_http_requests_in_flight)
sum by (state) (knowledge_core_db_pool_connections)
sum by (outcome) (rate(knowledge_core_notification_delivery_attempts_total[5m]))
max(knowledge_core_notification_outbox_oldest_pending_age_seconds)
```

多副本共享 outbox 时，各实例观测的是同一数据库队列，队列 gauge 应用 max，不能直接 sum；连接池和 HTTP 指标则按实例相加。

## 验证范围与真实环境验收

本地测试使用 OTLP HTTP protobuf 接收器验证三类信号、资源、TLS、鉴权、超时与导出隔离；验证 W3C 父子关系、异常日志关联、采样 exemplar 与敏感信息缺省。专用 PostgreSQL schema 执行完整迁移链，验证来源保存、重新认领、不同尝试的 Link、审计关联、回滚和租约保护；Redis 与 SMTP 保留技术包测试。架构违规样例随 go test 执行。

真实环境须单独验收：先确认三条 pipeline 和后端接收能力，再通过受控请求核对 X-Trace-ID、Tempo 同步链路、Loki 的关联字段和两种内部链接、Prometheus exemplar 跳转、邮件 worker Link；随后模拟 Collector 不可用并确认 readiness 与业务提交保持正常，最后验证停机刷新。采样或遥测丢失可导致链接查不到 trace。本地协议通过不能证明跨集群连通或真实 Grafana 跳转已完成。

## 临时状态语义与指标

`pkg/ephemeral.Store` 的 Memory 与单实例 Redis 后端共用消费和限流契约。`Set` 替换已有键及其 TTL；
`Take` 原子消费状态值，包括空字符串。状态与计数器类型不匹配时拒绝操作，保留原数据；非法批次、
重复键和容量不足不消费任何有效计数器。成功执行的批次计入每个键的尝试，即使某个键已达限额而导致整批拒绝。
窗口从首次尝试开始，后续请求不延长；计数在 int64 上限饱和，避免溢出重新放行。

TTL 和限流窗口至少一毫秒，零值、负值、亚毫秒值返回 `ErrInvalid`；有效值截断不足整毫秒的部分。
空键、非正额度、空批次和 nil context 同样返回 `ErrInvalid`。`ErrMissing`、`ErrType`、`ErrClosed` 和
`ErrCapacity` 提供可判定的错误；`ErrCapacity` 只用于有条目上限的 Memory，Redis 连接或服务错误保留为后端错误。
两者关闭均幂等，关闭后的操作拒绝执行。操作前已取消的 context 不修改状态；Redis 命令发出后出现取消或
网络错误时，不能推断服务端没有执行，调用方应拒绝继续敏感操作。

Redis 状态为字符串、计数器为带到期时间的 hash。Lua 脚本先检查整个批次的类型及计数格式，再执行更新，
避免中途类型错误留下部分计数；decimal 字符串比较避免 Lua 浮点精度损失。依据
[Redis Lua 原子执行说明](https://redis.io/docs/latest/develop/programmability/eval-intro/) 和
[毫秒过期语义](https://redis.io/docs/latest/commands/pexpire/)。缓存仅保留可丢弃数据，不承诺跨进程重启或
版本升级保存 OAuth 状态及限流计数，不新增持久化迁移。

公共观测包装器覆盖两个后端。`operation` 只取 set/take/allow/ping/close；`outcome` 只取
success/missing/denied/capacity/invalid/closed/type_mismatch/canceled/failure。不记录键、值、邮箱、IP、令牌或错误正文。
Memory 的 entries 是仍保留的条目数，可能包含尚未按需清理的过期条目；capacity 是条目数上限，非字节配额。
指标采样仅获取常数时间的 map 长度，不扫描或清理缓存。Redis 不上报未知容量，不将其表示为零。
关闭包装器注销容量回调；原有 Redis 客户端 span 继续用于低层连接诊断。

模块测试用同一组行为场景验证两种后端；Redis 用 `KNOWLEDGE_CORE_REDIS_TEST_ADDR` 指向隔离临时实例，
测试只清理自身前缀的键。验收同时运行默认 SQLite 服务测试、限流中间件、指标导出维度检查和竞态检查。
