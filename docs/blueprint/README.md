# Agent 原生博客系统蓝图

本目录存放「Agent 原生博客系统」的产品蓝图、架构蓝图与路线图。蓝图描述**目标设计、边界与尚未
实现的规划**；已交付能力的权威描述仍以 `docs/architecture.md`、`docs/domain-design.md` 等既有
文档与代码为准。蓝图不得把规划项写成既成事实，也不得改写既有文档的事实陈述。

| 文档 | 职责 |
| --- | --- |
| [product.md](product.md) | 「Agent 原生」的定义、角色与协作模型、核心场景、信息架构、能力边界 |
| [architecture.md](architecture.md) | 目标限界上下文与依赖方向、存储抽象与方言能力矩阵、运行时假设、迁移与架构检查演进 |
| [agent-collaboration.md](agent-collaboration.md) | 成员型 Agent 的身份与凭证、提示词与角色/资源权限、多厂商模型提供方、平台 MCP、协作审计 |
| [content-media.md](content-media.md) | 内容与发布流、媒体与图床、公开阅读面与检索、配额与备份 |
| [roadmap.md](roadmap.md) | 阶段里程碑与验收标准、风险与依赖、技术债、待决问题 |

推荐阅读顺序：先 `product.md` 理解产品意图，再 `architecture.md` 理解技术边界，然后按需读
`agent-collaboration.md` 与 `content-media.md`，最后用 `roadmap.md` 判断实施顺序。

## 现状基线

### 已实现（位于工作区，尚未提交）

仓库已经从「PostgreSQL + Redis 底座」演进为「SQLite + 有界内存默认，PostgreSQL + Redis 可选」，
并已交付博客内容域与公开站点。以下事实均已核对到文件与行号。

| 能力 | 关键位置 | 说明 |
| --- | --- | --- |
| 方言选择 | `pkg/config/postgres.go`、`pkg/config/redis.go`、`cmd/app/svc/servicecontext.go` | `database.driver` 取 `sqlite`/`postgres`，`cache.driver` 取 `memory`/`redis`；默认 `sqlite` + `memory` |
| SQLite 运行参数 | `cmd/app/svc/servicecontext.go` | DSN 内联 `foreign_keys`、`journal_mode(WAL)`、`busy_timeout(5000)`、`_txlock=immediate`；连接数固定为 1 |
| 方言能力分支 | `pkg/database/transactions.go`、`internal/identity/infrastructure/store.go`、`internal/organization/infrastructure/store.go`、`internal/notification/infrastructure/store.go` | 只读快照隔离级别、邮箱串行锁、outbox 认领/清扫/续期/统计均已双分支 |
| 临时状态抽象 | `pkg/ephemeral/store.go` | `Store` 接口含 `Set`/`Take`（一次性消费）/`Allow`（原子固定窗口计数）；`Memory` 与 `Redis` 两种后端 |
| 内嵌迁移 | `sql/sqlite/{migrate.go,001_foundation.sql,002_content.sql}` | 启动时事务化执行，SHA-256 校验已应用脚本 |
| 快照备份 | `sql/sqlite/backup.go`、`cmd/app/backup.go` | `VACUUM INTO` 生成一致快照，拒绝覆盖已有文件 |
| 初始化 | `cmd/app/initialize.go`、`internal/identity/application/initialization.go` | 仅空账号库可初始化；账号、组织、所有者成员、审计同事务提交 |
| 博客内容域 | `internal/content/{domain/article.go,application/*,infrastructure/store.go}` | 文章聚合、不可变版本、修改提案、发布快照、分类标签、站点设置 |
| 跨上下文契约 | `internal/organization/contracts/{initialization.go,membership.go}` | `Initializer` 支持同事务初始化组织；`MembershipReader` 支持同事务读取活跃成员与有效角色 |
| 公开站点 | `cmd/app/routes/content/pages.go`、`ui/templates/blog.html` | `/` 列表与检索、`/posts/:slug` 文章页，Goldmark 默认安全渲染器 |
| 创作工作台 | `cmd/app/routes/content/handler.go`、`ui/static/workspace.html` | `/workspace` 登录、编辑、提案、站点设置；公开 API 在 `/api/v1/blog` |
| 接口文档 | `api/swagger/docs/`、`cmd/app/routes/content/openapi_contract.go` | Swagger 已随新增接口更新 |

### 尚未实现（本蓝图的对象）

| 缺口 | 现状证据 |
| --- | --- |
| Agent 成员与 API Token | `internal/` 下无 agent 上下文；`docs/domain-design.md` 明述「Agent 发布授权与 Token 能力范围尚未接入」 |
| 多厂商模型提供方配置 | 无 provider 注册、无密钥托管、无按 Agent 选择模型的配置 |
| 平台 MCP | 无 MCP 服务端、无工具定义、无外部 Agent 接入路径 |
| 媒体与图床 | 无上传端点、无媒体表、无文件存储端口；`internal/content` 不含 media 概念 |
| 聊天与协作消息 | `docs/architecture.md` 明述「文件、聊天和 Agent 能力尚未接入」 |
| 评论 | 无评论模型、表与路由 |
| 全文检索 | 公开检索当前仅为 SQL `LIKE` 匹配标题/正文/分类/标签 |
| 独立前端工程 | `ui/` 为内嵌原生 HTML/CSS/JS，无构建链与组件化 |

### 需要修正的不一致（技术债）

| 问题 | 证据 |
| --- | --- |
| 部门祖先链仍为 PostgreSQL 专属 | `internal/organization/infrastructure/store.go` 的 `Ancestors` 使用 `WITH RECURSIVE` + `ARRAY` + `=ANY`，无方言分支，SQLite 下会失败 |
| 双迁移链版本号不对齐 | `sql/sqlite/002_content.sql` 对应 PG 的 `sql/migrations/content/007_content.sql`；PG 的 `005_ddd_boundaries`、`006_observability` 无 SQLite 对等 |
| 两链列类型与约束不一致 | SQLite 用 `datetime`，PG 用 `timestamptz`；SQLite `attempts BETWEEN 0 AND 6` 与 PG `attempts >= 0` 不同 |
| SQLite 连接串未收敛到 `pkg/database` | `pkg/database/dsn.go` 只有 `PostgreSQLDSN`，SQLite DSN 内联在组合根 |
| 内存后端无遥测 | `pkg/observability/dependencies.go` 的缓存埋点仍绑定 `*redis.Client`，`ephemeral.Memory` 无插桩 |
| 站点设置未按组织隔离 | `content_site` 为全局单行 `id=1`，与「组织即站点」的目标冲突 |
| 提案缺少拒绝路径 | 迁移允许 `rejected` 状态，但 `ResolveProposal` 只以 `accepted` 调用 |
| 内容上下文无对外契约 | `internal/content/contracts/` 为空目录 |
| 集成测试默认跳过 | 需要 `KNOWLEDGE_CORE_NOTIFICATION_TEST_DSN` 与 `KNOWLEDGE_CORE_REDIS_TEST_ADDR`，否则并发与回滚路径不执行 |
| 残余过时文案 | 通知仓储注释仍称 PostgreSQL adapter；`/readyz` 的接口描述仍写 PostgreSQL and Redis |

## 与既有文档的边界

| 文档 | 权威范围 | 蓝图的关系 |
| --- | --- | --- |
| `docs/architecture.md` | 已实现的依赖方向、请求流程、配置、迁移运维、可观测性 | 蓝图交叉引用，不修改 |
| `docs/domain-design.md` | 已实现上下文中的业务语言、数据所有权、权限矩阵、强一致性边界 | Agent 与内容的**新增规则**写入蓝图，落地后再回填该文档 |
| `docs/identity-organization-api.md` | 已实现的 HTTP 认证与组织接口 | 蓝图不重复接口细节，新接口以 Swagger 为准 |
| `docs/observability.md`、`docs/dynamic-config.md`、`docs/notification-operations.md`、`docs/versioning.md` | 各自运行主题 | 蓝图仅在新能力影响其结论时交叉引用 |

## 术语

| 术语 | 含义 |
| --- | --- |
| 主体（Principal） | 可被授权、可署名的行为者总称，当前实现为人类账号 |
| 成员型 Agent | 作为组织一等成员存在的 Agent，拥有独立凭证、提示词、角色与资源权限 |
| 资源权限 | 在组织角色之外，针对具体资源（文章、媒体、站点）的额外授权边界 |
| 模型提供方 | 可被 Agent 选择的模型服务配置，包含厂商、端点、模型名与密钥引用 |
| 平台 MCP | 由本系统提供的对外工具接口，供外部 Agent 读写博客数据 |
| 站点 | 一个组织对应的公开博客，公开链接与设置属于该站点 |
| 发布快照 | 已发布文章的不可变版本，公开查询只读取它，草稿编辑不影响线上内容 |
| 提案 | 由成员（含 Agent）提交的候选修改，需被接受后才进入文章版本 |
| 临时状态 | 可丢弃的短期数据（OAuth 流程、限流计数），内存后端重启即失效 |
