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
