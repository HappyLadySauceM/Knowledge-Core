# 版本管理

## 版本来源与递增

`pkg/version.Version` 是源码中的基础版本，当前为 `v0.1.0`，采用 `vMAJOR.MINOR.PATCH` 格式。发布新版本时按语义化版本规则递增：不兼容的公开接口变更递增主版本，向后兼容的功能递增次版本，向后兼容的问题修复递增修订版本。`0.x` 表示项目仍在初始开发阶段。

构建分为开发版、候选版、稳定版。任何没有在当前提交上标记为稳定版本的构建都会使用候选版本号 `vX.Y.Z-rc.N`，不根据分支名改变后缀。首次候选版本从 `rc.1` 开始；工具读取本地 Git 标签，取同一基础版本已存在候选标签的最大序号再加一。标签只在本地存在时才会参与计算，因此构建前应获取远端标签。

若当前提交已经有匹配的 `vX.Y.Z-rc.N` 标签，构建会复用该候选版本号。若当前提交有精确匹配基础版本的稳定标签 `vX.Y.Z`，则使用无后缀的稳定版本号。稳定标签优先于同一提交上的候选标签。

## 构建与推进标签

先同步代码和标签，再构建候选镜像：

```bash
git fetch --tags origin
just build
```

`just build` 先通过 `just binary` 编译 `linux/amd64` 的 `bin/knowledge-core`，再构建 Next.js Standalone、组装生产依赖及版本清单，最后构建本地 Docker 镜像，默认名称为 `knowledge-core:<版本号>`。该流程不会创建 Git 标签，也不会推送镜像。

验证候选镜像后，维护者应在对应提交上创建刚验证过的候选标签。例如当前计算结果为 `v0.1.0-rc.1` 时：

```bash
git tag v0.1.0-rc.1
```

标签用于记录已验证的候选版本，并让之后的新提交从下一个序号继续。候选提交本身已有标签时重复构建会继续使用同一版本号。准备正式发布时，在发布提交上创建精确匹配基础版本的稳定标签，例如：

```bash
git tag v0.1.0
```

之后在该提交运行 `just build` 会生成 `knowledge-core:v0.1.0`。每个版本系列应先更新 `pkg/version.Version`，然后再生成候选构建。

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

- 统一包为 `ghcr.io/happyladysaucem/knowledge-core`，Zot 路径为 `knowledge-core/app`。原 API、Web 两个包冻结并保留历史版本。外部 GitOps 应切换到组合镜像和 3000 端口，并单独检查 Zot 的保留规则。
- 普通 PR 执行 Go 和 Web 校验及前端生产构建。涉及 Dockerfile、镜像构建脚本或构建工作流等变更的 PR 还会打包镜像并执行冒烟测试。所有 PR 均不发布。
- main 应用变更发布 7 位提交 SHA，分支最新提交推进 `edge`。仅文档变更不自动构建。手动跳过验证仅用于 main 的本地镜像测试。
- 稳定标签须与源码版本一致且提交已在 main 历史中。发布对应的 `vX.Y.Z`，只有最高稳定版本推进 `latest`。候选标签不进入稳定通道。已发布的稳定标签拒绝覆盖为不同摘要。
- 工作流在同一提交组装镜像并执行冒烟测试，发布任务读取通过测试的镜像归档。首次推送 `staging` 后，若新包尚未公开或未关联当前仓库，发布会停止。完成包设置后重跑发布任务。只有 GHCR 匿名核对、Zot 摘要核对和签名通过后才推进正式标签。
- GHCR 清理仅针对组合包，默认预演。保留最近 10 个开发版本、所有带稳定或通道标签的版本以及无标签清单。先检查预演输出，确认后可手动关闭 dry-run 执行。旧包不参与清理。
