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
  usecases --> notification[notification application]
  repositories --> outbox[notification outbox adapter]
  outbox --> pg[(PostgreSQL)]
  usecases --> redis[(Redis OAuth state and rate limits)]
  notification --> smtp[SMTP transport and bounded worker]
  notification --> outbox
  migrate[sql/migrate] --> config
  migrate --> pg
```

`main` 只处理进程信号和退出码。应用层装载并校验配置、创建服务上下文、构造路由、启动监听，并在取消信号时等待在途请求后关闭连接。`cmd/app` 不通过全局变量或 `init()` 隐式装配共享依赖。

新增业务时，版本化公开 HTTP DTO 放入 `cmd/app/types/api/v1`，路由注册与 HTTP 处理器放入 `cmd/app/routes/<domain>`，包含业务规则的限界上下文放入 `internal/<domain>/{domain,application,infrastructure}`。处理器依赖由路由构造显式传递；GORM 查询仅存在于 infrastructure；领域层不依赖 HTTP、GORM 或 Redis。跨上下文通过 ID 与应用层契约协作，不共享可变领域对象；为保持事务发件箱原子性，身份和组织基础设施层仅通过通知模块的事务写入器共享邮件存储契约。

## 身份与组织上下文

身份上下文管理邮箱注册、密码凭据、GitHub 外部身份和服务端会话。组织上下文管理组织、成员角色、部门树、成员部门关联和邀请。用户与成员关系是不同的聚合，账号不携带组织角色。组织及资源访问默认拒绝；内容模块必须同时核对组织 ID 和资源 ID，并调用授权端口。

认证使用带 `Secure`、`HttpOnly`、`SameSite=Lax` 的不透明 host-only Cookie。PostgreSQL 保存会话令牌摘要，Redis 只保存短期 OAuth 流程状态和限流计数。Argon2id 使用独立的四任务非阻塞并发上限。通知上下文管理固定邮件模板、AES-256-GCM 加密的事务发件箱和配置化的有界投递 worker；身份与组织仓储在业务事务中通过事务感知写入器追加邮件任务。SMTP 必须支持 STARTTLS，投递失败按有限次数退避重试。数据库快照通过独立 Prometheus 注册表发布，指标监听器仅绑定回环或私网地址。

## 请求与资源流程

HTTP 请求先取得安全的请求标识，再依次经过访问日志、错误日志、panic 恢复、请求体上限和并发限制；健康端点绕过业务并发令牌。响应使用 `{code,message,data}` 信封。公开错误仅含安全消息；内部错误只提供给服务端诊断和结构化英文日志。

PostgreSQL 和 Redis 在单一启动期限内并发进行连接检查，连接池大小和超时由配置固定限制。启动依赖失败会关闭已创建的资源。关闭流程先将 readiness 置为 false，再等待 HTTP graceful shutdown，最后关闭两个依赖的连接池。

`GET /livez` 检查本进程是否还能处理请求，不连接外部依赖。`GET /readyz` 对 PostgreSQL 与 Redis 并发检查，共享一个请求级超时；依赖异常和应用停止期间均返回 HTTP 503。

## 配置与安全

`pkg/options` 按配置域管理来源选项；每个域在自己的文件中定义默认值、Flags 和明确的 `KNOWLEDGE_CORE_` 环境变量映射。SMTP 凭据与邮件载荷加密密钥归 `notification` 配置域，认证会话与 OAuth 设置归 `identity`。`cmd/app/options` 为每条 API 命令创建独立 Viper 并汇总各域绑定，`pkg/config` 只表示解析完成的运行时模型，并从预配置的 Viper 读取 YAML、解码和校验。配置优先级为默认值、YAML、环境变量、显式 Flags。`sql/migrate` 独立加载 PostgreSQL 配置，不依赖 API 命令包。完整连接 URL 经组件转义构造；日志记录依赖名称而不记录凭据、完整 DSN、请求正文或认证请求头。

默认只监听本机，禁止代理伪造客户端来源，不配置宽泛的跨域策略。生产环境设置随机数据库密码，限制代理信任范围，并通过部署平台密钥管理注入敏感配置。SMTP 默认要求用户名和密码；仅当部署使用受信任的无认证中继时，才显式设置 `notification.smtp-allow-unauthenticated: true`，并保持凭据为空。配置迁移时，通知载荷密钥沿用原密钥以解密仍在队列中的邮件；之后按[通知运行与密钥轮换手册](notification-operations.md)执行轮换。Swagger 适合本地及受控开发环境；生产部署可设置 `swagger.enabled: false`。

身份与组织 API 响应设置 `Cache-Control: no-store` 和 `Referrer-Policy: no-referrer`。邮件链接落地页应在网页服务器上也设置 `Referrer-Policy: no-referrer`，并避免加载第三方资源；反向代理访问日志不得记录验证、重置和邀请链接中的查询参数。

发件箱认领由 PostgreSQL 发放一代递增的尝试号和一分钟租约。完成确认与失败重试均需匹配当前尝试号和未过期租约，防止旧 worker 覆盖新状态。过期数据由每 30 秒运行一次、每批最多 100 条的清理任务处理。SMTP 收到邮件 DATA 成功响应后即视为已接收；之后的 QUIT 或数据库确认失败不会触发立即重发，崩溃窗口仍按至少一次投递语义处理。

## 迁移运维

迁移 CLI 与 API 独立运行。SQL 文件使用至少三位数的递增前缀，数字版本全库唯一。迁移 CLI 在专用连接获取 session advisory lock，以校验和检测迁移漂移，并在同一事务内执行整份 SQL 与记录版本。`email_outbox` 的表结构由 `notification/003_notification_outbox.sql` 创建，状态索引由 `notification/003_notification_outbox.sql` 和 `notification/004_notification_outbox_metrics.sql` 管理；身份与组织只通过通知仓储的事务写入器追加邮件。开发阶段曾将发件箱 DDL 从 `identity/001_identity.sql` 移到通知迁移，并修改了该历史文件：旧本地开发库必须销毁后重新执行完整迁移。若任何共享或持久化环境已经记录旧版校验和，迁移 CLI 会拒绝运行；不得绕过校验或手工改迁移记录，应先停止发布并单独制定向前迁移。除这次明确记录的开发阶段例外外，任何共享环境应用后的迁移文件都不可修改。工具不自动修补已应用文件、不自动执行迁移，也不创建任何知识业务表。
