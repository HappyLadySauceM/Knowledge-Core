# Knowledge Core

单站主博客。读者可以按分类、标签、年月或关键词查找文章，使用昵称留言。站主在管理后台编写 Markdown、设置首页精选、管理公开媒体和审核评论。

## 本地开发

需要 Go 1.26、Node.js 24、pnpm 10.22。默认使用 SQLite、内存缓存和本地媒体目录。先在项目根目录启动 API。

```bash
KNOWLEDGE_CORE_IDENTITY_WEB_BASE_URL=https://localhost:3000 go run ./cmd
```

在另一个终端启动 Next.js。开发证书仅供本机使用。

```bash
cd web
pnpm install --frozen-lockfile
pnpm dev --experimental-https
```

打开 [博客](https://localhost:3000) 或 [后台](https://localhost:3000/admin)。空数据库首次启动会创建默认站主，用户名和初始密码均为 `KnowledgeCore`，首次登录需要改密。已有数据库沿用原站主凭据。对外开放前务必更改默认密码。

## 运行与升级

- 先离线备份数据库及媒体目录。SQLite 默认使用 `data/knowledge-core.db`，启动时自动执行增量迁移。PostgreSQL 需先运行 `bash sql/migrate.sh --config configs/config.yaml`。历史迁移按校验和保留。
- 生产环境设置 `KNOWLEDGE_CORE_IDENTITY_WEB_BASE_URL` 和 `KNOWLEDGE_CORE_WEB_ORIGIN` 为同一个 HTTPS 地址。Next.js 使用 `KNOWLEDGE_CORE_API_ORIGIN` 访问内部 API，默认值为 `http://127.0.0.1:8081`。通过 HTTPS 反向代理访问前端。
- 公开文章使用 `/posts/{slug}`。旧文章和保留的工作区链接重定向至新路径。管理客户端需更新为 `/api/v1/admin`。后台从会话确定站点，原协作接口已移除。
- 运行 `just api` 和 `just verify` 检查后端。前端验证见 [web](web/README.md)。

参阅 [架构](docs/architecture.md)、[领域设计](docs/domain-design.md)、[媒体存储](docs/media-storage.md)、[备份与恢复](docs/backup-restore.md)、[迁移](sql/migrate/README.md) 和 [接口文档](api/swagger/docs/swagger.yaml)。

## 本地示例

使用本地默认端口和 HTTPS 开发环境，先登录并完成首次改密。在 web 目录运行以下命令。密码仅在当前终端读取。

```bash
read -rp '站主用户名或邮箱 ' BLOG_USER
read -rsp '站主密码 ' BLOG_PASSWORD
export BLOG_USER BLOG_PASSWORD
pnpm demo
unset BLOG_USER BLOG_PASSWORD
```

脚本通过本地 API 创建 10 篇公开文章、2 篇草稿、5 个分类、15 个标签、13 张图片和 6 条评论。站主展示资料为空时会填入示例。启动站点不会自动导入。请保留本地清单 `data/blog-demo.json`，它记录导入的资源与版本。再次导入会跳过清单中已记录的项目。

清理前请备份数据库、媒体和清单，暂停访客写入。将上面的 `pnpm demo` 换成 `pnpm demo:clean` 可移除示例。清理会跳过版本已变更或新增了访客评论的文章，保留有引用的媒体和分类。修改过的站点设置会保留。清理过程中断或部分保留时请检查清单。

## 构建

- 基础镜像默认走集群内 Zot（`zot.infra-registry.svc.cluster.local:5000/infrastructure/{alpine,nginx,node}`），
  由 `gitops-infra` 的 `sync-base-images` 工作流同步；本地构建可用
  `docker build --build-arg BASE_IMAGE=alpine:3.22 .` 覆盖。
- CI 里前端依赖走 `registry.npmmirror.com`，Go 模块与 pnpm store 用 `actions/cache` 复用，
  cosign 二进制同样缓存；artifacts 只保留 1 天。
- 镜像 tag 是 7 位短 SHA，由 gitops 仓库的 Image Updater 自动开 PR；本仓库不再推送 digest 事件。
- 旧镜像由 Zot 保留策略（每仓库最近 10 个）与 ghcr 保留策略（每包最近 10 个）清理。
