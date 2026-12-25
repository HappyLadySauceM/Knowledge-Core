# 版本管理

## 版本来源与递增

`pkg/version/VERSION` 是源码中的基础版本，编译时嵌入 Go 程序，当前为 `v2.4.0`，采用 `vMAJOR.MINOR.PATCH` 格式。发布新版本时按语义化版本规则递增：不兼容的公开接口变更递增主版本，向后兼容的功能递增次版本，向后兼容的问题修复递增修订版本。`0.x` 表示项目仍在初始开发阶段。

本地构建和普通分支构建使用以下规则。任何没有在当前提交上标记为稳定版本的构建都会使用候选版本号 `vX.Y.Z-rc.N`，不根据分支名改变后缀。首次候选版本从 `rc.1` 开始；工具读取本地 Git 标签，取同一基础版本已存在候选标签的最大序号再加一。标签只在本地存在时才会参与计算，因此构建前应获取远端标签。

若当前提交已经有匹配的 `vX.Y.Z-rc.N` 标签，构建会复用该候选版本号。若当前提交有精确匹配基础版本的稳定标签 `vX.Y.Z`，则使用无后缀的稳定版本号。稳定标签优先于同一提交上的候选标签。

## 构建与推进标签

先同步代码和标签，再构建候选镜像：

```bash
git fetch --tags origin
just build
```

`just build` 先通过 `just binary` 编译 `linux/amd64` 的 `bin/knowledge-core`，再构建 Next.js Standalone、组装生产依赖及版本清单，最后构建本地 Docker 镜像，默认名称为 `knowledge-core:<版本号>`。该流程不会创建 Git 标签，也不会推送镜像。

## GitHub 发行

- **每日候选版** 北京时间每天 08:15 计划运行。与上次公开发行比较，应用、依赖、构建、部署或配置有变化才发布。仅文档、技能或工作流变化跳过。自最近正式版以来有 `!` 或 `BREAKING CHANGE:` 时升主版本，有 `feat` 时升次版本，否则升修订版本。同一系列按已有标签递增 `-rc.N`。候选版供隔离测试，不推进 `latest` 或 `edge`。
- **正式版** 打开 [Actions → 构建并发布 Knowledge-Core 镜像](https://github.com/HappyLadySauceM/Knowledge-Core/actions/workflows/build-images.yml)，选择 Run workflow 和 `main`，填写高于上一正式版的版本号（如 `v2.1.0`），保持 `skip_verify` 关闭。可使用刚发布过 RC 的提交。仅测试时留空版本并开启 `skip_verify`。
- **版本与说明** 发行时锁定触发提交，版本由工作流注入，不回写源码。请在准备新版本系列时同步源码基础版本。不要预先推送发行标签，推送标签不会触发发行。正式版优先读取 `docs/releases/vX.Y.Z.md`，否则按提交类型汇总。候选版列出上次发行后的提交。自动列表最多展示最近 50 条，并提供完整比较链接。
- **失败重试** 在原工作流的构建产物过期前使用 Re-run failed jobs，复用相同镜像和同一提交的草稿。遇到已存在的标签、摘要冲突或基准版本改变时，先核对日志与已发布内容。禁止移动已发布标签。若仅最后一步更新镜像 latest 失败，核实 GitHub 最新正式版、固定镜像摘要和签名后，将同一摘要重新标记为 latest。

## Docker Compose

默认生产部署见 [README](../README.md)。本地使用 PostgreSQL 与 Redis 时，先确保宿主机配置指向本地数据库和端口，并使用与 Compose 一致的凭据。构建需要 Go、Node.js 24、pnpm 和 Docker。

```bash
git fetch --tags origin
just build
docker compose up -d postgres redis
KNOWLEDGE_CORE_DATABASE_DRIVER=postgres bash sql/migrate.sh --config configs/config-example.yaml
docker compose --profile app up --build -d
```

先等待 PostgreSQL 就绪再执行迁移。开发 Compose 的应用以命名卷保存媒体，数据库和 Redis 沿用原挂载。旧版 Compose 的 api 服务需要先停机，避免和新服务同时写入。直接执行 Docker 构建前必须先准备好 `bin/.seed`，修改源码后重新执行 `just build`。

## 镜像发布

- GitHub 托管的 Ubuntu 24.04 Runner 仅向 `ghcr.io/happyladysaucem/knowledge-core` 发布组合镜像。仍从 Zot 拉取的部署需切换到该地址，容器端口为 3000。历史镜像保留。
- 同一 PR 的新提交取消旧运行。普通 PR 并行执行 Go 和 Web 校验，再执行前端生产构建。涉及 Dockerfile、镜像构建脚本或构建工作流等变更的 PR 还会打包镜像并执行冒烟测试。所有 PR 均不发布。
- main 应用变更发布 7 位提交 SHA，分支最新提交推进 `edge`。仅文档变更不自动构建。手动跳过验证仅用于 main 的本地镜像测试。
- 版本镜像使用完整发行版本号，已有标签拒绝覆盖为不同摘要。正式版公开后更新 `latest`。
- 构建任务复用 Next.js standalone 依赖并检查符号链接，将 `scripts/build/release.pub` 放入镜像。冒烟测试通过后，独立发布任务读取镜像归档。发布与清理共用串行队列。首次推送 `staging` 后，若新包尚未公开或未关联当前仓库，发布会停止。完成包设置后重跑发布任务。匿名核对 GHCR 摘要后，使用 Cosign 按摘要签名，再用仓库公钥验签，通过后才推进正式标签。轮换签名密钥时需同步更新公钥，并考虑已部署版本的升级信任链。
- GHCR 清理仅针对组合包，默认预演。保留最近 10 个开发版本、所有带稳定或通道标签的版本以及无标签清单。先检查预演输出，确认后可手动关闭 dry-run 执行。旧包不参与清理。

## 发行包与版本检查

后台直接查询 [GitHub Releases](https://github.com/HappyLadySauceM/Knowledge-Core/releases) 的 `/repos/HappyLadySauceM/Knowledge-Core/releases/latest` 接口，再按返回的正式标签下载对应的清单和签名。只接受稳定版标签、有效签名、来源为 `main` 且版本完全匹配的清单。未发布正式版、缺少清单和网络失败分别显示。客户端不读取源码分支或镜像标签，推送 main 不会产生正式版提醒。

自 v1.1.0 起，发行包还提供独立的 [1Panel 本地应用包](../deploy/1panel/README.md)，应用目录取去掉 v 的版本号，镜像使用同一版本标签。

发行构建通过镜像校验后，CI 将同一提交的 Go 程序、Next.js Standalone、迁移器和两套 SQL 打包为 `knowledge-core-vX.Y.Z-linux-amd64.tar.gz`。GitHub Release 先创建草稿，归档、`manifest.json`、`manifest.sig` 和 `release.pub` 上传完成并核对归档摘要后才公开。只有最高稳定版推进 latest。若上传中断，先核对草稿、已发布的镜像摘要及日志，避免覆盖已有稳定版。

清单记录版本、提交、发行说明、归档大小与 SHA-256、运行环境、最低版本、迁移校验和及回退兼容声明。Cosign 使用原有 ECDSA 密钥对清单签名。正式镜像和 edge 镜像在构建时写入公钥。自行部署时须独立核对公钥来源，不能将从待验证更新源临时下载的公钥用作信任根。轮换密钥前先分发带新公钥的基础镜像。

站主可在「系统设置 → 系统更新」或 `/admin/updates` 查看版本。读取 `GET /api/v1/admin/updates` 只查看缓存。手动执行 `POST /api/v1/admin/updates/check` 需要站主会话和 CSRF 令牌，每分钟最多联网一次。检查仅读取正式版元数据、清单和签名，不会安装、重启或执行迁移。

| 部署环境变量 | 用途 |
| --- | --- |
| `KNOWLEDGE_CORE_UPDATE_CHECK` | 设为 `false` 完全关闭检查联网。 |
| `KNOWLEDGE_CORE_UPDATE_PUBLIC_KEY` | 可信 PEM 公钥路径。默认读取镜像内 `/opt/knowledge-core/seed/release.pub`。本地构建和独立运行需自行提供可信公钥。 |

启用检查且有有效公钥时，启动后五分钟内进行首次检查，此后约每 24 小时检查一次，网络失败按 1 至 24 小时退避。检查结果保存在进程内存中，重启后重新检查。清单不存在、联网失败和签名错误均单独显示，失败时保留上次验签成功的版本。更改部署配置后重启应用。

## 后台一键更新

首次启用需要同时部署含 `launcher --managed` 的新镜像和新版 [生产 Compose](../docker-compose.production.yaml)。已发布的 v1.0.0 只支持检查，必须先用部署工具更换镜像。切换前先停旧实例，完成[离线备份](backup-restore.md)，另行保管密钥。不要对同一数据目录运行多个实例。

仅 Linux amd64 单实例、SQLite 和本地媒体支持安装。数据库和媒体路径都要位于容器的 `/var/lib/knowledge-core/data/` 下。生产 Compose 用独立的 `app-releases` 卷保存程序和任务，初次使用从镜像复制程序。容器内启动器以受限能力的 root 运行，API 和备份使用 UID 10001，Web 使用 UID 10002。确保 UID 10001 可以读取配置、写入 data 和 backups。不可向业务进程开放版本卷写权限。普通非托管容器、PostgreSQL 和外部媒体仍使用部署工具升级。

在「系统设置 → 系统更新」检查版本，阅读发行说明后点击「一键更新」并确认停机。只安装支持候选验证的签名包（`min_launcher: 2`）。启动器重新查询正式版、验签并比对清单摘要，下载和解包期间站点继续服务。预留升级包、解包后程序和完整数据备份的空间。下载准备限时 20 分钟，离线备份与归档校验限时 30 分钟。维护时入口返回 503，`/livez` 仍可访问。关闭浏览器不影响任务。

`POST /api/v1/admin/updates/install` 只接受检查结果中的 `version` 和 `manifest_sha256`，需要站主会话和 CSRF。返回 202 和任务 ID。同一目标的进行中任务共用 ID。站主可通过 `GET /api/v1/admin/updates/jobs/{id}` 查看任务，后台保留最近 10 条记录。安装只更新应用，基础镜像、Node 和启动器仍由部署工具维护。普通 Compose 重建时复用原版本卷，即使更换镜像也不会覆盖当前应用。带有 `KNOWLEDGE_CORE_PANEL_IMAGE` 的新版 1Panel 模板会让配套启动器在镜像版本更高时，先校验迁移历史并备份，再验证和切换镜像内的程序。相同版本沿用当前程序，旧镜像不会自动降级程序。详见 [1Panel 升级指南](../deploy/1panel/README.md)。需要改用另一套初始程序时，先确认数据兼容并备份，在停机后挂载全新版本卷，保留原卷以便恢复。

### 维护期间排查

```bash
docker compose -f docker-compose.production.yaml exec knowledge-core knowledge-core launcher --status
docker compose -f docker-compose.production.yaml logs --tail=100 knowledge-core
```

- `current.json` 原子记录当前程序目录、上一版和任务。备份位于宿主机 `backups/upgrade-<任务 ID>/`，独立保留。手工维护时使用状态中 `current` 对应的 `/var/lib/knowledge-core/updates/<current>/api/knowledge-core`，容器 PATH 中的命令始终来自初始镜像。
- 下载、备份或 Web 试启失败时保留旧版。验证中断后，重启会先检查归档并在维护状态下验证候选程序。只有签名明确声明可回退且 SQLite 迁移记录与原版完全一致时才尝试切回。当前 CI 默认不声明可回退。
- `recovery` 表示需要人工处理。保留原卷、数据库、媒体、配置和备份，核对日志及实际迁移记录。解决环境故障后可临时在 Compose 的 launcher 命令中追加 `--retry`，重建单个实例重新验证同一目标，完成后移除该参数。不要手改版本指针或直接启动旧版访问已迁移的数据库。
- 若需还原，停止全部写入，在独立的空数据卷和空媒体目录中，使用升级前程序及原配置执行 [restore 流程](backup-restore.md)。先在隔离环境核对账号、内容、附件及密钥，再切换流量。禁止覆盖在线数据。
