# 现有模块验收记录

2026-10-08，在 Windows 本机完成单实例验收。范围固定为组织、存储、临时状态、身份、通知、
内容和内嵌工作台，不含 Agent、媒体上传、聊天、模型连接、MCP 或全文检索。

| 模块 | 独立提交 | 主要验证 |
| --- | --- | --- |
| 组织与部门 | `e0e6b49` | SQLite/PG 祖先、层级合法性、独立连接竞争及回滚 |
| 存储与运行底座 | `857c8a6` | 默认启动、迁移回滚与漂移、连接清理、备份恢复 |
| 临时状态 | `a1bea9b` | Memory/Redis 消费、限流、TTL、容量及操作指标 |
| 身份与初始化 | `a4b815d` | 初始化原子性、会话撤销、CSRF/OAuth、关闭邮件无残留 |
| 通知与 outbox | `d47a56d` | 双方言租约、代次、重试、终止与业务/入队事务 |
| 博客内容 | `131abae` | 审核互斥与审计回滚、版本、分页、发布快照、部署边界 |
| 工作台与公开页面 | `fa17337` | 实际浏览器审核闭环、输入保留、读取竞态、分页与安全文本 |

所有模块先执行 `make api`，再执行 `make verify`；生成 Swagger 随接口审查。
最后一次完整检查为当前代码，配置隔离临时 PostgreSQL 16 / Redis 7 容器，未连接业务数据。
额外 `go test -race -count=1 -json` 覆盖下列十个包，JSON 记录为十包通过、零失败、零跳过：

```powershell
# 环境变量指向独立临时容器，完成后销毁容器。
# KNOWLEDGE_CORE_NOTIFICATION_TEST_DSN
# KNOWLEDGE_CORE_MIGRATION_TEST_DSN
# KNOWLEDGE_CORE_REDIS_TEST_ADDR
make api
make verify
go test -race -count=1 ./cmd/app/svc ./cmd/app/router ./cmd/app/assembly ./internal/notification/infrastructure ./pkg/ephemeral ./internal/identity/infrastructure ./cmd/app/middleware ./pkg/observability ./pkg/database ./sql/migrate
```

默认后端的连续流程由 `TestSQLiteDeploymentAcceptance` 验证：

> 初始化 → 登录 → 创建部门与成员分配 → 创作 → 接受提案 → 发布 → 编辑草稿 →
> 驳回提案 → 撤回 → 备份 → 关闭源数据库 → 从快照启动 → 核对恢复结果。

恢复核对包括有效会话、成员部门关系、私有草稿、审核身份/时间/理由、审核审计和撤回后不可公开读取。
现有测试另验证未撤回的固定发布快照与未发布草稿同时恢复。

浏览器使用临时 SQLite 部署、CLI 初始化的合成账号和真实登录。
当时的浏览器回归脚本覆盖创作/提交/接受/驳回/发布/撤回和文章/提案/历史分页；旧页面及其专用脚本现已移除，后续界面验收在 `web/` 执行。
受控延迟与 409 响应验证新输入及新文章选择不会被旧响应覆盖；候选脚本字符串保持纯文本。
脚本不属于应用启动依赖，数据库、二进制、截图及浏览器临时记录不提交。

边界：未调用真实 SMTP 或 GitHub；对应测试使用受控传输。未宣称多实例能力或资源消耗数字。
PostgreSQL/Redis 条件测试在无环境变量时仍会跳过，后续涉及它们的改动必须再次在临时容器中实际运行。
新功能继续按模块设计与验收，此次记录不代表未实现能力已经完成。
