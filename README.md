# Knowledge-Core

Knowledge-Core 是面向个人知识内容与检索能力的后端服务基础工程。当前仓库提供 Go REST API、PostgreSQL 与 Redis 运行底座、健康探针、API 文档和独立 SQL 迁移工具。

## 技术栈

| 层 | 技术 |
| --- | --- |
| HTTP API | Go 1.26、Gin、Cobra、Viper、结构化 `slog` |
| 持久化与缓存 | PostgreSQL、GORM、pgx、Redis |
| API 文档 | Swaggo、gin-swagger |
| 本地服务 | Docker Compose（PostgreSQL 16、Redis 8） |

身份与组织模块位于 `internal/identity` 和 `internal/organization`，采用 domain、application、infrastructure 分层。HTTP handler 与请求/响应 DTO 位于 `cmd/app/routes`；PostgreSQL 保存账号、会话和组织关系，Redis 保存短期 OAuth 状态与限流计数。

## 项目结构

```text
Knowledge-Core/
├── cmd/                 # 进程入口、应用编排、HTTP 路由与 API 类型
├── pkg/                 # 配置、基础设施辅助工具与版本信息
├── configs/             # 可提交的 config-example.yaml
├── api/swagger/docs/    # 生成并提交的 Swagger 文档
├── sql/migrate/         # 独立 SQL 迁移 CLI
├── sql/migrations/      # 按数字版本排序的 SQL 迁移
├── scripts/api/         # Swagger 生成脚本
├── docker-compose.yaml  # PostgreSQL、Redis 与可选 API 容器
└── docs/                # 架构与开发说明
```

进程入口保持轻量。`cmd/app` 负责配置加载、依赖装配和 HTTP 生命周期；路由将共享服务显式传入处理器；PostgreSQL 和 Redis 连接由 ServiceContext 创建并在停止时释放。共享 `pkg` 不依赖 `cmd`。

## 本地启动

要求安装 Go 1.26、Docker Compose v2。首先准备本地配置：

```powershell
Copy-Item configs/config-example.yaml configs/config.yaml
```

启动 PostgreSQL 与 Redis；数据保存在忽略版本控制的仓库 `data/` 目录：

```powershell
docker compose up -d postgres redis
```

应用 SQL 迁移，然后启动 API：

```powershell
.\sql\migrate.ps1 -config configs/config.yaml
go run ./cmd --config configs/config.yaml
```

默认监听 `127.0.0.1:8081`。`/livez` 返回进程存活状态，`/readyz` 检查 PostgreSQL 与 Redis，`/api/v1/version` 返回非敏感构建信息，`/swagger/index.html` 提供 API 文档。

Dockerfile 使用预先编译的二进制。使用 Compose 构建 API 前先运行 `make binary`；需要直接构建带版本号的本地镜像时运行 `make build`：

```powershell
make binary
docker compose --profile app up --build -d
```

镜像版本、候选标签和稳定版本的管理流程见[版本管理文档](docs/versioning.md)。

认证路由默认关闭。启用前配置 `identity.enabled: true`、SMTP TLS 服务器、HTTPS 网页地址和随机 32 字节 Base64 邮件载荷密钥。通知密钥和 SMTP 凭据通过 `KNOWLEDGE_CORE_NOTIFICATION_*` 环境变量注入；GitHub 客户端密钥通过 `KNOWLEDGE_CORE_IDENTITY_GITHUB_CLIENT_SECRET` 注入。GitHub 登录还需设置 OAuth App ID 和精确回调地址。

本地端口 `8081`、`5433`、`6380` 仅绑定回环地址，避免与 Beehive-Blog 的默认端口冲突。Compose 中的 `knowledge_core_local` 数据库密码仅供本地开发；生产环境必须设置 `KNOWLEDGE_CORE_DATABASE_PASSWORD` 并通过部署平台密钥管理注入，不能沿用示例值。

## 配置

设置加载优先级为：**默认值 → YAML 文件 → `KNOWLEDGE_CORE_` 环境变量 → 显式命令行参数**。例如：

```powershell
$env:KNOWLEDGE_CORE_DATABASE_PASSWORD = 'development-only-secret'
go run ./cmd --config configs/config.yaml --http-port 8082 --log-level debug
```

环境变量名称使用大写下划线，例如 `KNOWLEDGE_CORE_SERVER_MAX_CONCURRENT_REQUESTS`。示例配置的完整字段见 [`configs/config-example.yaml`](configs/config-example.yaml)；本地 `configs/config.yaml` 不提交版本控制。仅在确实通过可信反向代理提供服务时设置 `server.trusted-proxies`。

API 命令为每个配置域提供同域前缀的 Flags。原有 `--http-address`、`--http-port`、`--postgres-host`、`--postgres-port`、`--redis-host`、`--redis-port` 和 `--log-level` 保持不变；HTTP、PostgreSQL、Redis 其余字段分别使用 `--http-*`、`--postgres-*`、`--redis-*`，Swagger 使用 `--swagger-enabled`。例如：

```powershell
go run ./cmd --config configs/config.yaml --http-port 8082 --postgres-max-open-conns 60 --redis-pool-size 48 --swagger-enabled=false
```

各域 Options 文件负责自己的默认值、Flags 和环境变量映射；`pkg/config.Config` 是解析后的运行时配置。迁移命令独立读取 PostgreSQL 配置，可使用 `KNOWLEDGE_CORE_DATABASE_*` 环境变量，但不接受 API Flags。

## 动态配置

服务启动后会监听配置文件，改动无需重启即可生效的字段由热更新白名单控制，当前仅 `logging.level`：保存 `configs/config.yaml` 后日志级别在秒级生效。其余字段属于重启型字段，运行时变更只会被记录为 `configuration changes require restart to take effect` 告警，进程继续使用启动值。所有变更只记录键名、不记录取值，避免敏感信息进入日志。

配置源是可插拔的：`Source` 接口产出快照，`Provider` 负责解码、校验与原子替换，本地文件源内置防抖与轮询看门狗兜底。Nacos 集群接入点与 `pkg/registry` 服务注册发现接口已预留但当前未启用，契约见 [`docs/dynamic-config.md`](docs/dynamic-config.md)。

## SQL 迁移

将递增版本 SQL 文件放入 `sql/migrations/<domain>/NNN_description.sql`。数字版本必须全库唯一。每份文件在单独的事务中执行。迁移程序使用单个 PostgreSQL 会话级 advisory lock，记录 SHA-256 校验和，并拒绝修改已应用的迁移；服务启动不会自动执行迁移。

PowerShell：

```powershell
.\sql\migrate.ps1 -config configs/config.yaml
```

Linux / macOS：

```bash
bash ./sql/migrate.sh --config configs/config.yaml
```

完整约定与开发检查见 [`sql/migrate/README.md`](sql/migrate/README.md) 和 [`docs/architecture.md`](docs/architecture.md)。重新生成 Swagger 可执行 `scripts/api/swag.ps1` 或运行 `bash ./scripts/api/swag.sh`。

业务模块、权限矩阵和事务边界见 [领域设计](docs/domain-design.md)。涉及领域开发时遵循
[DDD skill](.agents/skills/ddd/SKILL.md)，由 AGENTS.md 和 coding 入口路由加载。
架构检查随 `go test ./...` 执行；005 迁移校验存量不变量后转换所有权角色，部署时显式执行迁移工具。
