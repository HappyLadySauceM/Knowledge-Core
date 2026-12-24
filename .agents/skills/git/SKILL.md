---
name: git
description: 在 Knowledge-Core 仓库提交、改写提交（amend/rebase/squash/cherry-pick）、创建或删除分支、发起或合并 PR 时，约束提交信息格式（Conventional Commits，基于 Angular 约定）、提交粒度与分支命名。普通问答和只读查看历史不需要使用。
---

# git

提交信息、分支名与 PR 标题共用一套 Conventional Commits（基于 Angular 约定），
让历史可按 type/scope 过滤，人工提交与 CI 自动化提交保持同一形态。

## 提交信息格式

```text
<type>(<scope>): <description>

[可选正文]

[可选 footer]
```

- `type` 必填，只用下方词表里的小写值，不自造。
- `scope` 可省略；有值时用小写与连字符，写受影响模块，不写文件路径。
- `description` 用祈使句或动宾短语，不以句号结尾，控制在 50 字符内（硬上限 72）。
- 标题与正文之间空一行；正文说明「为什么」，不复述 diff，每行不超过 72 字符。
- 破坏性变更在 type/scope 后加 `!`，并在 footer 写 `BREAKING CHANGE: <影响>`；
  关联 issue 用 footer `Refs: #123`，关闭用 `Closes: #123`。

### type 词表

| type | 用途 |
| --- | --- |
| feat | 新增用户可见能力 |
| fix | 修复缺陷 |
| docs | 只改文档或说明性注释 |
| style | 只改格式，不改行为 |
| refactor | 重构，不新增能力也不修缺陷 |
| perf | 性能优化 |
| test | 新增或调整测试 |
| build | 构建脚本、依赖、镜像 |
| ci | CI/CD 工作流与仓库自动化 |
| chore | 配置、脚本、版本号、清理等杂务 |
| revert | 回滚既有提交，正文写被回滚的 commit |

### scope（本仓库）

- 领域模块：`agent`、`collaboration`、`content`、`execution`、`identity`、
  `knowledge`、`media`、`notification`、`organization`。
- 技术层：`api`、`web`、`db`、`test`、`ci`、`docs`、`scripts`。
- 一个提交跨多个模块时，scope 取最主要的一个，其余在正文说明。

## 提交粒度

- 一个提交只做一件事，能独立验证与回滚；大改动按可编译、可回滚的最小单元拆分。
- 格式化、重命名与行为改动分开提交。
- 不提交调试输出、临时文件、生成物、密钥与本地配置；不提交 WIP 中间态。

## 开发工作树

每项新功能或新 Agent 窗口首次改代码前，执行以下步骤。同一窗口继续同一任务时复用自己的工作树。

1. 用 `git status --short --branch` 和 `git worktree list` 核对现有改动、分支和工作树。
2. 执行 `git fetch origin main`，成功后以 `origin/main` 为基线。拉取失败先排查并重试，
   不使用过期的本地分支开工。
3. 按下方命名规则选用未占用的分支和仓库外的独立目录，执行
   `git worktree add --no-track -b <branch> <path> origin/main`。
4. 进入新目录，确认 `git rev-parse HEAD origin/main` 输出相同且工作区干净。
   修改、生成、测试和提交均在该目录执行。不得切换、暂存、重置或清理其他工作树的改动。

## 分支与 PR

- 不直接提交或 push 到 `main`：每个任务先开分支，改完开 PR，`main` 只接受合并结果。
- 分支名 `<type>/<scope>/<description>`，与提交信息同源：`type` 与 `scope` 取自上面的词表，
  `description` 用 2–4 个 kebab-case 短词概括改动，例如 `feat/agent/tool-permissions`、
  `fix/zot/ca-trust`、`ci/image/tag-format`；没有合适 scope 时用 `<type>/<description>`。
- 一个分支只服务一个功能或修复：多个独立改动分别开分支、分别开 PR，不要攒成一个 PR；
  同一功能的后续修改继续追加到原分支。
- PR 标题复用同一条提交信息格式；正文写清动机、影响面与验证方式。
- 合并方式固定 Squash and merge，禁止 merge commit 与 rebase merge：优先开启自动合并
  `gh pr merge --auto --squash`。
- 仓库未开启 auto-merge 或 auto-merge 不可用时，由 agent 自己跟踪检查状态，通过后立即
  手动执行 `gh pr merge --squash`，不要停在「PR 已创建」就结束。
- 一条分支上的多个提交会被压成一个，PR 标题必须能独立概括整条分支；需要保留多个提交
  就拆成多个 PR。
- 确认 PR 已合并且本地分支仍指向 PR 最后一个提交，检查任务工作树干净后，从外部执行
  `git worktree remove <path>`。只清理本任务创建的工作树和分支。若远端源分支仍在且未更新，
  用 `git push origin --delete <branch>` 删除。Squash 合并后可用 `git branch -D <branch>`
  清理已核对的本地分支。执行 `git fetch origin main` 更新远端跟踪引用，保留其他窗口的检出状态。
- 例外：仓库文档写明必须人工审批的改动保持人工合并，例如 prod 镜像更新与 Renovate 的版本升级。
- 合并前保持分支与目标分支同步，优先 rebase，避免无意义的 merge 提交。

## 自动化提交

- 自动化产物的显示文本与它产出的提交共用同一套格式：workflow 的 `name:`、
  自动提交与 PR 标题都写成 `<type>(<scope>): <description>`，前缀与该自动化实际做的事一致。
- `.github/workflows/ghcr-retention.yml`（显示名
  `chore(cleanup): Update from GHCR cleanup automation`）只调 GitHub API 删除旧 package
  版本，不产生提交；不要为它补提交动作。
- 清理类自动化统一 `chore(cleanup): ...`，镜像同步与写回统一 `chore(image): ...`。
- 修改构建与清理链路时按 `ci:` 或 `chore(ci):` 记录，例如
  `ci: 镜像改用 7 位短 SHA tag`、`feat(ci): 新增 ghcr 包版本保留策略`。

## 反例

```text
update code                       # 缺 type/scope，无法按类型检索
fix: 修复 bug                     # 描述空洞，正文没有触发条件
chore: update knowledge core image # 缺 scope，描述不是祈使句
docs: 修改 README.md              # 描述写文件名，应写改了什么
```

## 完成条件

改动已在 `<type>/<scope>/<description>` 分支上提交、PR 标题与提交信息一致、自动合并已启用，
且单个提交可独立回滚时，即可结束本次提交操作。不要重写已推送的他人提交，也不为满足规范
扩大改动范围。
