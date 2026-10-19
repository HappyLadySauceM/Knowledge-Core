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

SQLite 迁移由 `sql/sqlite` 内嵌、事务化执行，校验已应用脚本的 SHA-256。`backup` 在所有 API/后台停止后的独占 OS 维护屏障下使用 `VACUUM INTO`，复制实际所需附件/已校验暂存代次与 SHA 清单；`restore` 校验数据库所需清单及真正空目标，先写对象再不可覆盖地发布数据库。主密钥独立保护；旧 SQL-only 路径必须显式选择且不是完整备份。完整边界见 [备份恢复](backup-restore.md)。PostgreSQL 的独立迁移 CLI 不接受 SQLite 配置。

## 身份与组织上下文

模型、权限矩阵、锁顺序及事务表统一维护在 [领域设计](domain-design.md)，开发流程由 [DDD skill](../.agents/skills/ddd/SKILL.md) 约束。博客内容已接入文章、版本、提案及发布快照；media 已实现稳定附件、字节、写入代次和事务引用，agent 已实现三协议模型连接、加密凭据与独立配置；execution 已实现持久队列、运行租约/fence、幂等工具、产物、明确附件导入与计划；collaboration 已接入人类群聊、固定修订引用与读游标，Agent 受限回复、停止/重试、消息转任务及群置顶资料已接入，knowledge 已实现人工审核、正式版本、来源、反馈与维护；Skill/知识固定执行引用、真实提炼及持久安静窗口已接入，受限自动策略只接受可证明的首条原话，其余保留人工审核。写仓储按聚合定义，分页查询独立；成员展示经身份契约有界批量补齐。组织读取使用可重复快照，写入使用组织、拓扑及目标成员锁；SQL 获取事实，领域策略判断合法性。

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

迁移 CLI 与 API 独立运行。SQL 文件使用至少三位数的递增前缀，数字版本全库唯一。迁移 CLI 在专用连接获取 session advisory lock，以校验和检测迁移漂移，并在同一事务内执行整份 SQL 与记录版本。`email_outbox` 由通知迁移 003 管理。领域重构新增 `organizations/005_ddd_boundaries.sql`，不修改既有 001–003；校验存量所有权、部门环路和主部门后，转换角色、补充版本与 topology，并移除跨上下文外键。存量异常明确失败，由维护者调查数据，不能绕过校验或静默修正。此前开发版历史迁移校验和不同的环境仍需独立制定向前迁移，不能手改迁移记录。`platform/006_observability.sql` 为 outbox 增加 W3C 来源与请求标识，为审计增加 trace/span 标识；旧任务字段默认空，继续处理。新增业务继续追加迁移，不修改既有校验和。knowledge 已有自有目录、候选、不可变版本、来源和反馈表；完整接口及当前未交付提炼边界见 [知识工作区](knowledge-workspace.md)。

## 架构验证

`tools/architecture` 是开发期架构检查工具，随 `go test ./...` 加载 AST 和 Go 类型信息，检查层间依赖、跨上下文内部引用、公开用例领域类型泄漏、ORM/HTTP 标签、可变聚合状态和静态表引用。运行时代码禁止依赖 `tools`。业务适配器的 GORM SQL 入口要求常量字符串，模型要求明确的本上下文表映射，并禁止迁移与底层连接逃逸；违规样例验证检查能够失败。检查能力有静态分析边界，事务与并发仍由专用 PostgreSQL schema 回归验证。Redis 测试使用独立实例；缺少实例时测试跳过，不能声称已验证。

`cmd/app/assembly` 是运行时事务绑定适配器，生产装配会调用它；其 `*_test.go` 是验证这些适配器的集成测试，沿用 Go 同目录测试约定。该包只绑定各上下文端口与同一事务，禁止导入领域模型或直接执行业务 SQL。开发检查、生成器等工具放在 `tools`，不要以“集成”命名为由移动运行时代码。

## 技术支撑与可观测性

`internal` 只保留业务上下文；上下文拥有的业务持久化、密码端口适配和 GitHub 身份转换仍属于其 infrastructure。通用技术能力放在 `pkg`：审计存储、cryptoutil、SMTP、logging、observability。`pkg` 不导入 `internal` 或 `cmd`；观测 DTO 在 `cmd/app/assembly` 转换，应用追踪端口只暴露标准库 context 和 error，领域层不依赖观测。

`pkg/observability` 管理隔离的 SDK provider、W3C 传播、依赖 span、有限维度指标及非阻塞导出。`pkg/logging` 从 context 补齐关联字段，以 JSON 本地输出和官方 slog bridge 异步导出日志。HTTP 响应保留 `X-Request-ID`，新增 `X-Trace-ID`。同步链路涵盖 HTTP、用例、PostgreSQL、Redis、GitHub 和 SMTP；邮件通过事务内保存的 producer 上下文建立 Span Link，worker 的每次尝试独立创建 trace。

运行参数、指标映射、平台参考和真实环境验收步骤统一维护在 [可观测性接入](observability.md)。应用不部署 Prometheus、Loki、Tempo 或 Grafana，也不再提供独立 `/metrics` 监听器。架构检查包含公共包反向依赖、领域观测依赖和工具依赖的违规样例。

## 博客内容接口

`internal/content` 保持 domain、application 和 infrastructure 分层。文章工作单元在同一事务中绑定内容仓储和组织成员读取契约。Go 服务通过 HTTP API 暴露内容应用服务，界面统一由独立的 `web/` 工程承载。

公开 API 位于 `/api/v1/blog`，组织文章 API 位于 `/api/v1/organizations/:organization_id/articles`，遵循已有 Cookie 和 CSRF 规则。Go 不再提供 `/`、`/posts/:slug`、`/workspace` 或 `/static/:name` 页面与静态资源路由；健康检查和 Swagger 文档继续保留。

## 独立前端与真实接入

产品语义在 2026-10-09 统一为文档知识库：现有文章即文档，用户和 Agent 可编辑草稿，发布保持独立快照。
工作台与公开预览使用文档称呼；Go 的 Article、接口与 SQL 命名暂未改变。文档／附件权威来源、Eino／MCP／Skill
职责及后台与沙箱边界见 [文档与 Agent 工作区设计](blueprint/document-agent-workspace.md)。该文明确区分设计与已实现原型。

`web/` 使用 Next.js App Router、React、TypeScript、Tailwind CSS 和定制 shadcn/ui。真实登录、邀请接受、文档/提案/历史/发布、组织管理、附件与完整站点设置通过同源 Next `/api/v1` 转发 Go；服务端源地址仅来自部署配置。转发保持 Host/Origin、Cookie/独立 Set-Cookie、CSRF、正文流和取消，浏览器不直接跨源访问 Go。私有响应 no-store，TanStack Query 不自动重试写入，退出取消请求并清空缓存；领域授权仍由 Go 负责。

公开列表和阅读在服务器动态读取已发布快照，无共享数据缓存；草稿不改变公开数据，未知及撤回文档返回 404。公开页面生成真实标题描述，工作区与认证入口继续 noindex/no-store。CodeMirror 编辑器与差异按需加载；本地缓冲不随读取刷新覆盖，CAS 冲突需人工合并。不可变版本记录实际编辑者，提案支持分类标签。

附件使用本地 `os.Root` 或 S3 私有桶，不可变内部对象先写、短 SQL 事务再 CAS 登记；组织原子逻辑/暂存配额约束上传与退役对象。正文修订/提案/发布和站点素材经事务绑定的 media 契约登记引用，删除、转私有与公开替换受保护。字节读取保持当前授权及 Range，预览复用有界 PDF/Office worker；运行与已交付的离线协调备份边界见 [附件存储](media-storage.md)、[部署验收](backend-workspace-acceptance.md)。

模型连接与 Agent 配置已真实接入：TanStack Query 分页读取、版本冲突保留表单、独立身份组合展示；凭据不返回客户端，Eino 三协议使用受限传输层。详见 [模型与 Agent](agent-models.md)。任务/看板/详情/历史/计划已连接真实服务，采用轮询，浏览器不拥有后台生命周期；[执行边界与恢复](execution-tasks.md)说明事务、预算与限制。人类群聊 API/前端已接入，Agent 回复/停止/重试与明确消息转任务、群置顶资料已接入，知识页已接入真实人工审核、维护、来源、反馈与历史恢复，Agent Skill 选择和固定执行引用已接入，模型提炼/持久安静窗口及受限自动审核事务已接入；隔离 `src/lib/demo` 仅保留原型规则和测试，不参与已接入页面的生产数据链。协作底层已保存群、参与者、不可变消息和读游标，通过同事务共享授权屏障与群配置的独占屏障协调撤权；content/media 的来源索引与执行快照已消费这一权限契约。群源读取须同时具备当前人类资源权限与全部来源群资格，管理员不例外；人类消息发送及事务引用已接入，读取文档引用使用固定修订及其来源，消费方引用列表按群和消息资源权限过滤；Agent 回复复用相同有界 SQL 队列与租约/fence，固定上下文且无业务写工具，提交前复核当前群和原发起者。群置顶保存独立文档修订和附件稳定 ID，与引用及审计原子提交；资料可见性不因置顶扩张。当前接口和验收边界见 [群聊与来源](collaboration.md)。

生产构建生成 Next.js standalone 输出，构建脚本同时复制必要静态资源；自托管 Next.js 需要 Node 服务。
真实 HTTPS 浏览器验收使用临时 SQLite、真实 Go CLI 初始化与独立生产 Next，不复用用户服务。权限、会话与业务事务归 Go；未完成模块不声称交付。接口接入边界、运行方式和测试见
[前端说明](../web/README.md)，视觉令牌和屏幕交付见 [设计规范](../web/design/README.md)。

## 组织与部门模块验收

部门祖先读取不再依赖 PostgreSQL 的 ARRAY/ANY：双方言共用递归 CTE，取得固定行事实后按父引用
重建最近父节点优先的链。UNION 去重使损坏环的查询有限终止；领域策略仍负责拒绝环路及不完整链。
祖先上限为 1024，超限作为输入错误返回，不继续创建或移动；部门接口形状保持不变。

`cmd/app/assembly/organization_hierarchy_test.go` 对 SQLite 与隔离 PostgreSQL schema 运行相同场景，
覆盖层级、输入拒绝、边界、查询取消、单组织约束和审计失败回滚。既有移动及删除/分配竞争测试现已
覆盖双方言，并核对最终引用与审计；SQLite 竞争及只读快照场景使用两个独立连接池，避免把单连接
排队误当成数据库一致性证明。PostgreSQL 验收使用临时容器，不连接实际业务数据。
