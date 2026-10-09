# 架构与运行约定

## 依赖方向

```mermaid
flowchart LR
  main[cmd/main.go] --> app[cmd/app: command and lifecycle]
  app --> config[pkg/config and pkg/options]
  app --> service[ServiceContext]
  app --> router[Router and middleware]
  router --> handlers[HTTP handlers]
  handlers --> usecases[identity and organization application]
  usecases --> domain[DDD domain models]
  usecases --> repositories[repository ports]
  usecases --> notification[notification contracts]
  usecases --> contracts[identity and organization contracts]
  composition[cmd/app/assembly: explicit UoW] --> repositories
  composition --> outbox[notification outbox adapter]
  outbox --> pg[(SQLite 默认 / PostgreSQL 可选)]
  repositories --> redis[(有界内存默认 / Redis 可选)]
  notification --> smtp[SMTP transport and bounded worker]
  notification --> outbox
  migrate[sql/migrate] --> config
  migrate --> pg
```

`main` 只处理进程信号和退出码。应用层装载并校验配置、创建服务上下文、构造路由、启动监听，并在取消信号时等待在途请求后关闭连接。`cmd/app` 不通过全局变量或 `init()` 隐式装配共享依赖。

新增业务时，版本化公开 HTTP DTO 放入 `cmd/app/types/api/v1`，路由与 handler 放入 `cmd/app/routes/<domain>`，业务上下文放入 `internal/<domain>/{domain,application,infrastructure,contracts}`。handler 只调用应用用例并转换 HTTP 数据，不构造领域对象或管理会话轮换事务。domain 只依赖标准库；跨上下文仅访问 contracts。`cmd/app/assembly` 将身份、组织、通知及技术审计适配器绑定到同一 GORM 事务，不包含业务规则；`cmd/app/svc` 负责组合根。应用层通过明确的 UoW callback 获取事务端口，不把数据库连接放入 context。notification 的独立 DeliveryWork 为 worker 绑定投递事务。

## 轻量运行

默认持久化为 SQLite，临时状态为 `pkg/ephemeral` 的有界内存实现。`database.driver` 和 `cache.driver` 分别选择数据库及临时状态后端；不需要启动 Docker、SMTP 或遥测平台。SQLite 使用 WAL、外键检查、5 秒有界锁等待和立即写事务，固定单连接；只读组织快照使用 SQLite 支持的隔离级别。PostgreSQL 仍使用原有行锁和可重复读取。

`init` 命令通过身份应用初始化所有者，事务中调用组织初始化契约，将账号、所有者成员、组织及审计一起提交。初始化拒绝非空账号库；密码计算在事务外进行。关闭 SMTP 时，邮件准备端口在产生业务写入前返回暂不可用，不静默丢弃邮件。

SQLite 迁移由 `sql/sqlite` 内嵌、事务化执行，校验已应用脚本的 SHA-256。`backup` 使用 SQLite 的 `VACUUM INTO` 生成一致快照，并拒绝覆盖已有文件。PostgreSQL 的独立迁移 CLI 不接受 SQLite 配置。

## 身份与组织上下文

模型、权限矩阵、锁顺序及事务表统一维护在 [领域设计](domain-design.md)，开发流程由 [DDD skill](../.agents/skills/ddd/SKILL.md) 约束。博客内容已接入文章、版本、提案及发布快照；文件、聊天和 Agent 能力尚未接入。写仓储按聚合定义，分页查询独立；成员展示经身份契约有界批量补齐。组织读取使用可重复快照，写入使用组织、拓扑及目标成员锁；SQL 获取事实，领域策略判断合法性。

认证使用带 `Secure`、`HttpOnly`、`SameSite=Lax` 的不透明 host-only Cookie。所选数据库保存会话令牌摘要，临时状态后端只保存短期 OAuth 流程状态和限流计数。Argon2id 通过密码端口实现，使用独立的四任务非阻塞并发上限。通知上下文管理固定邮件模板、AES-256-GCM 加密的事务发件箱和配置化的有界投递 worker；应用经通知契约入队，由集成适配器保证与业务状态原子提交。SMTP 必须支持 STARTTLS，投递失败按有限次数退避重试。数据库快照通过通知观察端口交给公共 OpenTelemetry 指标实现，以 OTLP HTTP/protobuf 推送至既有 Collector。

## 请求与资源流程

HTTP 请求先设置浏览器安全响应头，再取得安全的请求标识，再创建 W3C server span，依次经过访问日志、错误日志、panic 恢复、协作式请求期限、请求体上限和并发限制；健康端点绕过业务并发令牌和业务期限。`server.request-timeout` 默认 15 秒，必须小于 `server.write-timeout`；可通过 `KNOWLEDGE_CORE_SERVER_REQUEST_TIMEOUT` 或 `--http-request-timeout` 设置。期限传递至业务和依赖调用，超时返回安全 504；已写响应不会被覆盖。处理器须响应 context 取消。响应使用 `{code,message,data}` 信封。公开错误仅含安全消息；内部错误只提供给服务端诊断和结构化英文日志。

PostgreSQL 和 Redis 在单一启动期限内并发进行连接检查，连接池大小和超时由配置固定限制。启动依赖失败会关闭已创建的资源。关闭流程先将 readiness 置为 false，再等待 HTTP graceful shutdown，等待通知 worker 完成有界确认与重试后关闭连接池，最后有界刷新并关闭遥测 provider。Collector 可用性不参与 readiness。

`GET /livez` 检查本进程是否还能处理请求，不连接外部依赖。`GET /readyz` 对 PostgreSQL 与 Redis 并发检查，共享一个请求级超时；依赖异常和应用停止期间均返回 HTTP 503。

## 配置与安全

`pkg/options` 按配置域管理来源选项；每个域在自己的文件中定义默认值、Flags 和明确的 `KNOWLEDGE_CORE_` 环境变量映射。SMTP 凭据与邮件载荷加密密钥归 `notification` 配置域，认证会话与 OAuth 设置归 `identity`。`cmd/app/options` 为每条 API 命令创建独立 Viper 并汇总各域绑定，`pkg/config` 只表示解析完成的运行时模型，并从预配置的 Viper 读取 YAML、解码和校验。配置优先级为默认值、YAML、环境变量、显式 Flags。`sql/migrate` 独立加载 PostgreSQL 配置，不依赖 API 命令包。完整连接 URL 经组件转义构造；日志记录依赖名称而不记录凭据、完整 DSN、请求正文或认证请求头。

默认只监听本机，禁止代理伪造客户端来源，不配置宽泛的跨域策略。生产环境设置随机数据库密码，限制代理信任范围，并通过部署平台密钥管理注入敏感配置。SMTP 默认要求用户名和密码；仅当部署使用受信任的无认证中继时，才显式设置 `notification.smtp-allow-unauthenticated: true`，并保持凭据为空。配置迁移时，通知载荷密钥沿用原密钥以解密仍在队列中的邮件；之后按[通知运行与密钥轮换手册](notification-operations.md)执行轮换。Swagger 适合本地及受控开发环境；生产部署可设置 `swagger.enabled: false`。

全局响应设置 nosniff、DENY、防嵌入 CSP、明确来源策略和设备权限限制。HSTS 使用 `max-age=31536000`，仅直接 TLS 或可信连接对端声明 HTTPS 时发送，不包含子域与 preload。身份与组织 API 响应设置 `Cache-Control: no-store` 和 `Referrer-Policy: no-referrer`。邮件链接落地页应在网页服务器上也设置 `Referrer-Policy: no-referrer`，并避免加载第三方资源；反向代理访问日志不得记录验证、重置和邀请链接中的查询参数。

发件箱认领由 PostgreSQL 发放一代递增的尝试号和一分钟租约。完成确认与失败重试均需匹配当前尝试号和未过期租约，防止旧 worker 覆盖新状态。过期数据由每 30 秒运行一次、每批最多 100 条的清理任务处理。SMTP 收到邮件 DATA 成功响应后即视为已接收；之后的 QUIT 或数据库确认失败不会触发立即重发，崩溃窗口仍按至少一次投递语义处理。

## 迁移运维

迁移 CLI 与 API 独立运行。SQL 文件使用至少三位数的递增前缀，数字版本全库唯一。迁移 CLI 在专用连接获取 session advisory lock，以校验和检测迁移漂移，并在同一事务内执行整份 SQL 与记录版本。`email_outbox` 由通知迁移 003 管理。领域重构新增 `organizations/005_ddd_boundaries.sql`，不修改既有 001–003；校验存量所有权、部门环路和主部门后，转换角色、补充版本与 topology，并移除跨上下文外键。存量异常明确失败，由维护者调查数据，不能绕过校验或静默修正。此前开发版历史迁移校验和不同的环境仍需独立制定向前迁移，不能手改迁移记录。`platform/006_observability.sql` 为 outbox 增加 W3C 来源与请求标识，为审计增加 trace/span 标识；旧任务字段默认空，继续处理。本次不会自动执行真实数据库迁移，也不创建知识业务表。

## 架构验证

`tools/architecture` 是开发期架构检查工具，随 `go test ./...` 加载 AST 和 Go 类型信息，检查层间依赖、跨上下文内部引用、公开用例领域类型泄漏、ORM/HTTP 标签、可变聚合状态和静态表引用。运行时代码禁止依赖 `tools`。业务适配器的 GORM SQL 入口要求常量字符串，模型要求明确的本上下文表映射，并禁止迁移与底层连接逃逸；违规样例验证检查能够失败。检查能力有静态分析边界，事务与并发仍由专用 PostgreSQL schema 回归验证。Redis 测试使用独立实例；缺少实例时测试跳过，不能声称已验证。

`cmd/app/assembly` 是运行时事务绑定适配器，生产装配会调用它；其 `*_test.go` 是验证这些适配器的集成测试，沿用 Go 同目录测试约定。该包只绑定各上下文端口与同一事务，禁止导入领域模型或直接执行业务 SQL。开发检查、生成器等工具放在 `tools`，不要以“集成”命名为由移动运行时代码。

## 技术支撑与可观测性

`internal` 只保留业务上下文；上下文拥有的业务持久化、密码端口适配和 GitHub 身份转换仍属于其 infrastructure。通用技术能力放在 `pkg`：审计存储、cryptoutil、SMTP、logging、observability。`pkg` 不导入 `internal` 或 `cmd`；观测 DTO 在 `cmd/app/assembly` 转换，应用追踪端口只暴露标准库 context 和 error，领域层不依赖观测。

`pkg/observability` 管理隔离的 SDK provider、W3C 传播、依赖 span、有限维度指标及非阻塞导出。`pkg/logging` 从 context 补齐关联字段，以 JSON 本地输出和官方 slog bridge 异步导出日志。HTTP 响应保留 `X-Request-ID`，新增 `X-Trace-ID`。同步链路涵盖 HTTP、用例、PostgreSQL、Redis、GitHub 和 SMTP；邮件通过事务内保存的 producer 上下文建立 Span Link，worker 的每次尝试独立创建 trace。

运行参数、指标映射、平台参考和真实环境验收步骤统一维护在 [可观测性接入](observability.md)。应用不部署 Prometheus、Loki、Tempo 或 Grafana，也不再提供独立 `/metrics` 监听器。架构检查包含公共包反向依赖、领域观测依赖和工具依赖的违规样例。

## 博客页面与接口

`internal/content` 保持 domain、application 和 infrastructure 分层。文章工作单元在同一事务中绑定内容仓储和组织成员读取契约。HTTP 与内嵌网页共用内容应用服务；`ui` 内嵌静态界面与模板，无需单独的前端运行服务。公开 Markdown 由 Goldmark 默认安全渲染器处理，禁用原始 HTML 和危险 URL；其他用户文本由 HTML 模板自动转义，页面设置限制脚本来源的 CSP。

`/` 与 `/posts/:slug` 是公开博客，`/workspace` 提供登录、文章编辑、提案和站点设置。公开 API 位于 `/api/v1/blog`，组织文章 API 位于 `/api/v1/organizations/:organization_id/articles`，遵循已有 Cookie 和 CSRF 规则。未保存的编辑不会被发布，浏览器对离开未保存草稿进行提示。

## 独立前端设计预览

产品语义在 2026-10-09 统一为文档知识库：现有文章即文档，用户和 Agent 可编辑草稿，发布保持独立快照。
工作台与公开预览使用文档称呼；Go 的 Article、接口与 SQL 命名暂未改变。文档／附件权威来源、Eino／MCP／Skill
职责及后台与沙箱边界见 [文档与 Agent 工作区设计](blueprint/document-agent-workspace.md)。该文明确区分设计与已实现原型。

`web/` 已采用 Next.js App Router、React、严格 TypeScript、Tailwind CSS 和定制 shadcn/ui，
统一公开博客和工作台的设计。当前设计预览有十个页面，涵盖博客、编辑审核、多 Agent 会话、
任务、Agent、文件、组织和站点设置，不读取 Go API 或数据库，
使用每个 Provider 独立的内存数据，路由切换共享、刷新重置；页面与响应头均禁止收录。
公开阅读与实时预览共用禁用原始 HTML 的 Markdown 渲染器，CodeMirror 编辑和差异按需加载。
新增模块通过成员、文章和文件 ID 关联；模拟执行并发上限为 2、队列总容量为 20，支持取消和授权复核。
文件仅在浏览器内存，栅格图像通过对象 URL 预览，文档及压缩包不解析；`asset:` 只作为素材 ID 引用。
草稿、历史、提案及发布引用保持删除保护，私有素材阻止公开发布；这些均为原型行为，不代表后端能力已实现。

生产构建生成 Next.js standalone 输出，构建脚本同时复制必要静态资源；自托管 Next.js 需要 Node 服务。
真实业务接口接入与 Go 页面移除留到下一阶段单独验收。权限、会话及业务事务仍归 Go，
当前设计预览不构成登录、授权或业务写入的实现。接口接入边界、运行方式和测试见
[前端说明](../web/README.md)，视觉令牌和屏幕交付见 [设计规范](../web/design/README.md)。

## 组织与部门模块验收

部门祖先读取不再依赖 PostgreSQL 的 ARRAY/ANY：双方言共用递归 CTE，取得固定行事实后按父引用
重建最近父节点优先的链。UNION 去重使损坏环的查询有限终止；领域策略仍负责拒绝环路及不完整链。
祖先上限为 1024，超限作为输入错误返回，不继续创建或移动；部门接口形状保持不变。

`cmd/app/assembly/organization_hierarchy_test.go` 对 SQLite 与隔离 PostgreSQL schema 运行相同场景，
覆盖层级、输入拒绝、边界、查询取消、单组织约束和审计失败回滚。既有移动及删除/分配竞争测试现已
覆盖双方言，并核对最终引用与审计；SQLite 竞争及只读快照场景使用两个独立连接池，避免把单连接
排队误当成数据库一致性证明。PostgreSQL 验收使用临时容器，不连接实际业务数据。
