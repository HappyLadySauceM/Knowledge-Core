# Knowledge-Core

Knowledge-Core 正在建设自托管的 Agent 原生博客系统，以组织承载人与 Agent 的协作。当前已实现身份、组织、通知、轻量运行底座及博客内容工作区；文件资产、聊天、Agent 执行与 MCP 尚待实现。默认使用 SQLite 和有界内存，无需 PostgreSQL、Redis 或 SMTP；保留 PostgreSQL 与 Redis 可选适配。

## 技术栈

| 层 | 技术 |
| --- | --- |
| HTTP API | Go 1.26、Gin、Cobra、Viper、结构化 `slog` |
| 持久化与临时状态 | SQLite、GORM、有界内存；可选 PostgreSQL、pgx、Redis |
| API 文档 | Swaggo、gin-swagger |
| 前端设计预览 | Next.js、React、TypeScript、Tailwind CSS、shadcn/ui；独立 `web/` 工程 |
| 本地服务 | Docker Compose（PostgreSQL 16、Redis 8） |

身份与组织模块位于 `internal/identity` 和 `internal/organization`，采用 domain、application、infrastructure 分层。HTTP handler 与请求/响应 DTO 位于 `cmd/app/routes`；所选 SQL 数据库保存账号、会话和组织关系；短期 OAuth 状态与限流计数默认使用内存，可切换 Redis。

## 项目结构

```text
Knowledge-Core/
├── cmd/                 # 进程入口、应用编排、HTTP 路由与 API 类型
├── pkg/                 # 配置、基础设施辅助工具与版本信息
├── configs/             # 可提交的 config-example.yaml
├── api/swagger/docs/    # 生成并提交的 Swagger 文档
├── web/                 # Next.js 公开博客与工作台设计预览
├── sql/migrate/         # 独立 SQL 迁移 CLI
├── sql/migrations/      # 按数字版本排序的 SQL 迁移
├── scripts/api/         # Swagger 生成脚本
├── docker-compose.yaml  # PostgreSQL、Redis 与可选 API 容器
└── docs/                # 架构与开发说明
```

进程入口保持轻量。`cmd/app` 负责配置加载、依赖装配和 HTTP 生命周期；路由将共享服务显式传入处理器；PostgreSQL 和 Redis 连接由 ServiceContext 创建并在停止时释放。共享 `pkg` 不依赖 `cmd`。

## 本地启动

前端设计预览可独立启动，不需要 Go、数据库或 Docker：

```powershell
cd web
pnpm install --frozen-lockfile
pnpm dev
```

使用 Node.js 24 LTS 与 pnpm 10.22，浏览 `http://localhost:3000`。
知识库、文档及协作、任务、Agent、文件、组织、站点设置及知识记忆共十一个页面使用明确标注的演示数据；
状态和本地文件在浏览器内存共享，刷新重置。新增模块暂未接入真实模型、上传或业务接口。
启动、生产构建和检查见 [前端说明](web/README.md)，界面规范和截图见 [设计交付](web/design/README.md)。
界面统一由 `web/` 承载，Go 服务仅提供业务 API、健康检查和 Swagger 文档。前端真实 API 接入尚未执行。

要求安装 Go 1.26。默认无需 Docker，可直接启动：

```powershell
go run ./cmd init --email owner@example.com --name Owner --organization Blog
go run ./cmd
```

初始化命令交互读取密码，不将密码写入命令行或日志。自动化环境可使用 `--password-stdin` 从标准输入读取。每个部署只允许创建一个组织。只有空账号库允许初始化；所有者账号、组织、成员和审计在同一事务中提交，失败时全部回滚。

本地初始化的 `--password-stdin` 读取一个密码，可带单个 LF 或 CRLF 结束符，其他空格和字符原样保留。
密码超过领域长度上限时明确拒绝，不截断输入；成功建立账号与组织后不能重复初始化。

默认数据库位于 `data/knowledge-core.db`，启动时自动应用内嵌 SQLite 迁移并检查历史校验和。写事务使用立即写锁；连接数固定为 1，避免连接池产生无界写竞争。内存 OAuth 状态和限流计数有容量限制，重启后失效；登录会话及业务状态持久化到数据库。

默认允许的网页来源为 `http://localhost:8081`，Cookie 保持 `Secure` 属性。后续接入 `web/` 时需将 `identity.web-base-url` 配置为实际网页来源，并通过同源转发访问 Go API；远程部署需 HTTPS。认证接口遵守来源与 CSRF 校验。

需要配置文件时复制示例：

```powershell
Copy-Item configs/config-example.yaml configs/config.yaml
```

若使用 PostgreSQL 和 Redis，显式配置 `database.driver: postgres` 与 `cache.driver: redis`，再启动依赖并运行独立 PostgreSQL 迁移：

```powershell
docker compose up -d postgres redis
.\sql\migrate.ps1 -config configs/config.yaml
go run ./cmd --config configs/config.yaml
```

SQLite 快照支持在线创建，源数据库必须已经存在且非空，目标文件必须不存在；备份命令只连接数据库，不启动缓存、邮件或遥测：

```powershell
go run ./cmd backup --destination data/backup.db
```

恢复时先停止应用，将旧数据库及其同名 `-wal`、`-shm` 文件一起移至保留目录，再将快照复制为配置的 SQLite 数据文件；不要直接复制运行中的数据库或遗留 WAL 文件。快照包含账号、凭据摘要、会话、组织、文章草稿、版本、提案、发布快照及邮件任务；SMTP 加密密钥若已配置，需在数据库之外安全备份。

Go API 默认监听 `127.0.0.1:8081`，不提供博客或工作台页面。公开内容 API 位于 `/api/v1/blog`，组织文章 API 位于 `/api/v1/organizations/:organization_id/articles`。当前支持 Markdown 草稿、分类标签与检索、不可变版本历史、修改提案、接受/驳回审核及版本冲突检查、发布与撤回、站点设置。公开内容读取固定的发布版本，后续草稿编辑不会改变线上文章。

`/livez` 返回进程存活状态，`/readyz` 检查实际配置的数据库与临时状态后端，`/api/v1/version` 返回非敏感构建信息，`/swagger/index.html` 提供 API 文档。

Dockerfile 使用预先编译的二进制。使用 Compose 构建 API 前先运行 `make binary`；需要直接构建带版本号的本地镜像时运行 `make build`：

```powershell
make binary
docker compose --profile app up --build -d
```

镜像版本、候选标签和稳定版本的管理流程见[版本管理文档](docs/versioning.md)。

认证默认启用，SMTP 默认关闭。开启邮件注册、密码重置和邮件邀请前，设置 `notification.enabled: true` 并配置 SMTP TLS 服务器和随机 32 字节 Base64 邮件载荷密钥。未启用邮件时，这些操作在业务写入前返回暂不可用；本地初始化、登录、会话与组织管理不依赖邮件。通知密钥和 SMTP 凭据通过 `KNOWLEDGE_CORE_NOTIFICATION_*` 环境变量注入；GitHub 登录需 OAuth App ID、精确回调地址及 `KNOWLEDGE_CORE_IDENTITY_GITHUB_CLIENT_SECRET`。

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

SQLite 内嵌迁移位于 `sql/sqlite/`，每份脚本有校验和，随应用启动执行。下面的独立迁移约定仅适用于 PostgreSQL。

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
