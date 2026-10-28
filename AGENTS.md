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

## 功能修改提交前审查

当待提交或待推送内容涉及代码功能修改时，执行 commit、push、创建 PR 或推送 PR 更新前，
必须先读取并完整执行 [review 技能](.agents/skills/review/SKILL.md)。该技能要求独立
subagent 审查、事实核实与修复复审，并在审查通过后执行本地功能测试及必要的前后端页面
联调；未通过审查和功能测试不得提交或推送。纯文档等非功能性修改不强制触发。
