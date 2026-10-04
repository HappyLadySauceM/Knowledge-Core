# 版本管理

## 版本来源与递增

`pkg/version.Version` 是源码中的基础版本，当前为 `v0.1.0`，采用 `vMAJOR.MINOR.PATCH` 格式。发布新版本时按语义化版本规则递增：不兼容的公开接口变更递增主版本，向后兼容的功能递增次版本，向后兼容的问题修复递增修订版本。`0.x` 表示项目仍在初始开发阶段。

构建分为开发版、候选版、稳定版。任何没有在当前提交上标记为稳定版本的构建都会使用候选版本号 `vX.Y.Z-rc.N`，不根据分支名改变后缀。首次候选版本从 `rc.1` 开始；工具读取本地 Git 标签，取同一基础版本已存在候选标签的最大序号再加一。标签只在本地存在时才会参与计算，因此构建前应获取远端标签。

若当前提交已经有匹配的 `vX.Y.Z-rc.N` 标签，构建会复用该候选版本号。若当前提交有精确匹配基础版本的稳定标签 `vX.Y.Z`，则使用无后缀的稳定版本号。稳定标签优先于同一提交上的候选标签。

## 构建与推进标签

先同步代码和标签，再构建候选镜像：

```bash
git fetch --tags origin
make build
```

`make build` 先通过 `make binary` 编译 `linux/amd64` 的 `bin/knowledge-core`，再构建本地 Docker 镜像，默认名称为 `knowledge-core:<版本号>`。该流程不会创建 Git 标签，也不会推送镜像。

验证候选镜像后，维护者应在对应提交上创建刚验证过的候选标签。例如当前计算结果为 `v0.1.0-rc.1` 时：

```bash
git tag v0.1.0-rc.1
```

标签用于记录已验证的候选版本，并让之后的新提交从下一个序号继续。候选提交本身已有标签时重复构建会继续使用同一版本号。准备正式发布时，在发布提交上创建精确匹配基础版本的稳定标签，例如：

```bash
git tag v0.1.0
```

之后在该提交运行 `make build` 会生成 `knowledge-core:v0.1.0`。每个版本系列应先更新 `pkg/version.Version`，然后再生成候选构建。

## Docker Compose

Compose 直接使用仓库根目录的 Dockerfile，而 Dockerfile 只负责复制预构建的二进制。为使二进制采用最新本地版本标签计算结果，每次 Compose 需要重新构建 API 镜像前，先同步标签，再从仓库根目录执行：

```bash
git fetch --tags origin
make binary
docker compose --profile app up --build -d
```

若需要由 Makefile 同时选择版本并构建带版本号的镜像，使用 `make build`。镜像仅构建在本地；推送到镜像仓库应由单独的发布流程完成。
