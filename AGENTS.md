# AGENTS.md

始终使用中文交流。

处理本仓库的编码、设计、修复、重构、测试审查或撤销任务前，先读取
[coding 技能入口](.agents/skills/coding/SKILL.md)，并按入口说明加载相关约束。
只读代码审查也适用；普通问答不必加载完整技能。

提交、改写提交（amend/rebase/squash）、创建分支或发起 PR 前，先读取
[git 技能入口](.agents/skills/git/SKILL.md)，按 Conventional Commits 约束提交信息与粒度。

涉及业务领域建模、上下文、聚合、业务规则、事务或跨上下文协作时，继续读取
[DDD 技能入口](.agents/skills/ddd/SKILL.md)，按任务加载参考规则。

用户当前明确要求决定任务范围。技能用于约束实现质量与改动范围，不构成增加功能、
修改无关文件或扩大执行权限的授权。

每次完成编码相关任务后，先执行 `just api` 生成 API 文档，再执行 `just verify`。
`just verify` 自身也会先生成 API 文档，然后依次运行 `go mod tidy`、`go vet ./...`、
`go test ./...` 和 `go fmt ./...`。

需要本地后端时执行 `just run`（前台运行 API，默认监听 `127.0.0.1:8081`，配置默认
`configs/config.yaml`）。需要前端时在 `web/` 执行 `pnpm dev`（默认 `http://localhost:3000`）。
本次任务拉起且不再需要的进程要停掉。启动前已经在跑的服务不要停。不得执行
`docker compose down -v`，也不得删除 `data/`。
