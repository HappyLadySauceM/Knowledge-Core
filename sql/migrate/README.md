# 数据库迁移

迁移程序位于 [`main.go`](main.go)，按数字版本顺序执行 `sql/migrations/` 下的递归 SQL 文件。它使用数据库配置建立独立 PostgreSQL 连接，以会话级 advisory lock 保证迁移互斥，并在 `schema_migrations` 中记录版本和 SHA-256 校验和。每份迁移在独立事务中执行。

迁移名称必须符合 `NNN_name.sql` 格式，例如 `sql/migrations/identity/001_users.sql`。编号必须唯一；程序拒绝空文件和非法文件名。已执行迁移的内容不可修改。更新数据库结构时请新增后续迁移。

开发阶段可在未共享的迁移历史中整理领域归属。本次一次性重整将发件箱建表语句从身份迁移移至通知迁移，并修改了 `identity/001_identity.sql`；本地开发库若已执行旧版迁移，必须销毁并从头重建。迁移校验和失败时不得绕过校验或手工修改迁移记录。若共享或持久化环境已经记录旧版校验和，必须停止发布并单独制定向前迁移；除上述明确记录的开发阶段例外外，共享环境已应用的迁移文件不可修改。

Windows：

```powershell
Copy-Item configs/config-example.yaml configs/config.yaml
docker compose up -d postgres redis
.\sql\migrate.ps1 -config configs/config.yaml
```

Linux / macOS：

```bash
cp configs/config-example.yaml configs/config.yaml
docker compose up -d postgres redis
bash ./sql/migrate.sh --config configs/config.yaml
```

迁移命令独立加载 PostgreSQL 配置，不依赖 API 命令或其他配置域。环境变量 `KNOWLEDGE_CORE_DATABASE_*` 覆盖 YAML 中的数据库设置；迁移 CLI 接受 `--config` 与 `--dir`，不接受 API 服务 Flags。迁移操作设有 15 分钟执行期限，并在中断退出前释放 advisory lock。

## PostgreSQL 集成测试

`go test ./...` 不要求外部数据库。需要运行迁移器的 PostgreSQL 集成用例时，将 `KNOWLEDGE_CORE_MIGRATION_TEST_DSN` 指向专用测试数据库。测试会创建随机临时 schema，并在结束时删除该 schema；该连接串只能指向可创建和删除测试 schema 的数据库，不要指向生产环境。

## SQLite 与 PostgreSQL 的最终结构

SQLite 由服务启动执行 `sql/sqlite/` 内嵌脚本，所有待应用脚本及迁移记录在一个立即写事务中提交。
失败时整个批次回滚；允许修复失败原因后重试，已应用脚本校验和不能修改。PostgreSQL 保留逐脚本事务、
独立迁移命令和会话锁，不改变两条迁移历史的编号。

| 逻辑结构 | SQLite | PostgreSQL |
| --- | --- | --- |
| 身份、组织、通知基础表 | `001_foundation` | `001_identity`、`002_organizations`、`003_notification_outbox` |
| 聚合版本、所有权、层级及租约约束 | 已纳入 `001_foundation` | `005_ddd_boundaries` |
| 执行关联字段 | 已纳入 `001_foundation` | `006_observability` |
| 博客文章、版本、提案与站点 | `002_content` | `007_content` |
| 提案审核元数据 | `004_content_review` | `008_content_review` |
| 非整数主键非空 | `003_primary_identity` 的插入/更新触发器 | 原生 PRIMARY KEY 非空约束 |

[SQLite rowid 表的非整数 PRIMARY KEY 不自动禁止 NULL](https://www.sqlite.org/lang_createtable.html)。新增迁移先拒绝已有非法主键，再增加保护，
不重建或改写历史表。发现非法数据时迁移失败，需排查数据来源并修复，不能绕过校验。

当前真实迁移测试比较全部业务表和列；两种后端均验证主键非空、outbox 尝试次数上下限、发送租约和
单行站点约束。延迟所有权外键在提交时拒绝缺失所有者并完整回滚；原有组织测试验证复合外键、所有权和成员分配；不以类型名相同作为兼容要求。
SQLite 的 `uuid`、`char(64)` 为类型亲和声明，不等同 PostgreSQL 的 UUID/定长类型校验，格式仍由领域输入校验负责。
`datetime` 与 `timestamptz` 的测试以实际时间点为准，使用非 UTC 输入和微秒精度往返，不要求返回时区名称一致。

SQLite 迁移失败、校验和漂移、取消备份清理及备份恢复测试无需外部服务。
表列对照与约束测试位于 `cmd/app/assembly/schema_integration_test.go`，PG 使用
`KNOWLEDGE_CORE_NOTIFICATION_TEST_DSN`；迁移器测试使用 `KNOWLEDGE_CORE_MIGRATION_TEST_DSN`。
两个地址均只允许指向隔离的一次性测试库；没有配置时 PG 测试明确跳过，不算通过。

SQLite 连接层保留驱动的 context 接口，并在失败 COMMIT 后执行 ROLLBACK，防止延迟外键错误让
未结束事务的连接回到池中；回滚也失败时标记连接无效，交由 `database/sql` 丢弃。

连接使用 [SQLite file URI](https://www.sqlite.org/uri.html) 对路径中的百分号、空格及井号转义，
Windows 驱动器路径使用 `/X:/` 形式。双方言延迟所有权校验依据
[SQLite 延迟外键](https://www.sqlite.org/foreignkeys.html#fk_deferred) 的提交行为验证。
