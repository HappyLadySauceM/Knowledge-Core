# 架构与运行约定

## 依赖方向

```mermaid
flowchart LR
  main[cmd/main.go] --> app[cmd/app: command and lifecycle]
  app --> config[pkg/config and pkg/options]
  app --> service[ServiceContext]
  app --> router[Router and middleware]
  router --> handlers[HTTP handlers]
  handlers --> service
  service --> pg[(PostgreSQL)]
  service --> redis[(Redis)]
  migrate[sql/migrate] --> config
  migrate --> pg
```

`main` 只处理进程信号和退出码。应用层装载并校验配置、创建服务上下文、构造路由、启动监听，并在取消信号时等待在途请求后关闭连接。`cmd/app` 不通过全局变量或 `init()` 隐式装配共享依赖。

新增业务时，沿用 `cmd/app/routes/<domain>`、`cmd/app/types/api/v1` 和 `pkg/<domain>` 的边界。处理器依赖由路由构造显式传递；数据库语句经服务和存储边界执行，API 响应映射由 HTTP 层负责。

## 请求与资源流程

HTTP 请求先取得安全的请求标识，再依次经过访问日志、错误日志、panic 恢复、请求体上限和并发限制；健康端点绕过业务并发令牌。响应使用 `{code,message,data}` 信封。公开错误仅含安全消息；内部错误只提供给服务端诊断和结构化英文日志。

PostgreSQL 和 Redis 在单一启动期限内并发进行连接检查，连接池大小和超时由配置固定限制。启动依赖失败会关闭已创建的资源。关闭流程先将 readiness 置为 false，再等待 HTTP graceful shutdown，最后关闭两个依赖的连接池。

`GET /livez` 检查本进程是否还能处理请求，不连接外部依赖。`GET /readyz` 对 PostgreSQL 与 Redis 并发检查，共享一个请求级超时；依赖异常和应用停止期间均返回 HTTP 503。

## 配置与安全

`pkg/options` 按配置域管理来源选项；每个域在自己的文件中定义默认值、Flags 和明确的 `KNOWLEDGE_CORE_` 环境变量映射。`cmd/app/options` 为每条 API 命令创建独立 Viper 并汇总各域绑定，`pkg/config` 只表示解析完成的运行时模型，并从预配置的 Viper 读取 YAML、解码和校验。配置优先级为默认值、YAML、环境变量、显式 Flags。`sql/migrate` 独立加载 PostgreSQL 配置，不依赖 API 命令包。完整连接 URL 经组件转义构造；日志记录依赖名称而不记录凭据、完整 DSN、请求正文或认证请求头。

默认只监听本机，禁止代理伪造客户端来源，不配置宽泛的跨域策略。生产环境设置随机数据库密码，限制代理信任范围，并通过部署平台密钥管理注入敏感配置。Swagger 适合本地及受控开发环境；生产部署可设置 `swagger.enabled: false`。

## 迁移运维

迁移 CLI 与 API 独立运行。SQL 文件使用至少三位数的递增前缀，数字版本全库唯一。迁移 CLI 在专用连接获取 session advisory lock，以校验和检测迁移漂移，并在同一事务内执行整份 SQL 与记录版本。工具不自动修补已应用文件、不自动执行迁移，也不创建任何知识业务表。
