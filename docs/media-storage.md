# 附件存储与运行约束

## 数据与授权

附件由 `internal/media` 管理：SQL 保存稳定 ID、所有者、名称、真实类型、大小、摘要、可见性、当前对象键及写入代次。字节使用本地磁盘或私有 S3 兼容桶；客户端永远看不到路径、对象键或存储凭据。不提供用户可见的附件版本历史。

- 默认私有，仅所有者、组织管理员/所有者可读写；公开附件仍可从公开字节入口读取。
- 覆盖、重命名、可见性与删除携带 `expected_generation`；冲突返回 409，不静默覆盖。
- 公开覆盖必须 `confirm_public_replacement: true`，且不能改变文件类别；全部引用仍指向同一附件 ID。
- 正文每次修订、提案、发布快照及站点素材通过共享 SQL 事务登记引用。有引用不可删除，有公开引用不可转私有；引用位置只展示当前可读消费方，隐藏引用仍保护删除。
- 发布引用必须为公开附件；站点 Logo/分享图必须为公开 PNG/JPEG/GIF/WebP。HTML、SVG、脚本及压缩包不能成为可执行预览。
- 后续群聊、任务、知识模块尚未交付；它们必须消费相同契约并增加来源约束，不能认为当前人类附件权限已代替群来源权限。

## 上传与配额

普通 JSON 请求仍受原 1 MiB/15 秒限制。只有精确匹配的上传字节路由使用独立流式正文上限、读取/写入期限和 context。单次上传先预留，再传输，最后在短事务中复核操作者、代次、配额、引用与审计。外部字节写入不占 SQL 事务；失败不移动旧指针。

默认每文件 20 MiB、每批 30 个且合计 100 MiB、组织当前附件总量 100 MiB，文本编辑最多 1 MiB 且为 UTF-8 txt/md。单个预留 10 分钟失效，上传默认 2 分钟；同组织最多 30 个未完成预留。批处理返回逐项结果，不保证全部成功。中止/过期释放逻辑预留，提交成功不被后续取消回滚。

旧对象、取消和失败对象保留内部退役记录，至少 30 分钟后由每分钟有界清扫删除。暂存连同当前字节受两倍组织配额的原子容量预算限制，反复取消/覆盖不能无限消耗磁盘。达到暂存限制时需等待清扫或排查存储故障，不能直接删除 SQL 记录绕过记账。磁盘可用空间仍应由部署监控；此预算不等于整个磁盘配额。

本地对象采用不可变 UUID 键、独占创建、文件/目录同步，`os.Root` 限制路径与符号链接逃逸。S3 使用固定大小单对象写入，不开放用户桶路径、长期私有预签名 URL 或远程下载工具；新对象失败时仍保留旧对象指针。

## 配置（重启生效）

```yaml
media:
  driver: local
  local-root: data/media
  max-file-bytes: 20971520
  quota-bytes: 104857600
  upload-timeout: 2m
  # driver: s3 时：
  s3-endpoint: s3.example.com
  s3-bucket: knowledge-core
  s3-region: us-east-1
  s3-secure: true
```

S3 桶需预先创建并保持私有；端点是主机与可选端口，不含协议、路径、查询或认证信息。通过 `KNOWLEDGE_CORE_MEDIA_S3_ACCESS_KEY`、`KNOWLEDGE_CORE_MEDIA_S3_SECRET_KEY` 注入专用最小权限凭据；需要读、写、删除指定桶内对象、检查桶存在及读取桶策略；启动拒绝带桶策略的桶，不需要公开桶。SDK 固定 `github.com/minio/minio-go/v7 v7.4.1`。本地目录必须挂载到持久卷；多进程必须共享同一个字节后端和数据库。不能直接切换后端/根目录并期望既有对象自动迁移。

其他环境键：`KNOWLEDGE_CORE_MEDIA_DRIVER`、`KNOWLEDGE_CORE_MEDIA_LOCAL_ROOT`、`KNOWLEDGE_CORE_MEDIA_MAX_FILE_BYTES`、`KNOWLEDGE_CORE_MEDIA_QUOTA_BYTES`、`KNOWLEDGE_CORE_MEDIA_UPLOAD_TIMEOUT`、`KNOWLEDGE_CORE_MEDIA_S3_ENDPOINT`、`KNOWLEDGE_CORE_MEDIA_S3_BUCKET`、`KNOWLEDGE_CORE_MEDIA_S3_REGION`、`KNOWLEDGE_CORE_MEDIA_S3_SECURE`。只有 logging.level 可以热更新；不可在线改小配额来代替安全清理。

## API 与前端

组织入口 `/api/v1/organizations/:organization_id`：

- `GET /files`：q/kind/visibility/offset/limit 筛选，默认 50、最多 100。
- `GET /files/:id`、`GET /files/:id/references`：授权元数据与引用位置。
- `POST /uploads`、`POST /uploads/batch`：预留，批量返回逐项 upload/error。
- `PUT /uploads/:upload_id/bytes`：原始字节，实际大小必须与预留一致；一次预留只能被认领一次。
- `DELETE /uploads/:upload_id`：取消尚未完成的预留。
- `PATCH /files/:id`：名称或可见性；`DELETE /files/:id`：删除；`POST /files/batch`：最多 30 项删除/公开/私有。
- `GET /files/:id/bytes`：当前会话授权下载、预览及 Range，`private, no-store`。

公开入口 `GET /api/v1/files/:id/bytes` 每次先复核当前可见性，再处理条件请求和 Range。响应使用代次/摘要 ETag、`max-age=0,must-revalidate`、nosniff 和沙箱 CSP；Next 转发采用更严格 no-store。私有下载没有永久外链。

`web/` 文件页支持真实上传进度/中止、逐项批处理、过滤、复制稳定 ID、覆盖、文本编辑与只读预览。Office/PDF 复用有界 worker 与净化规则，不解压执行压缩包、不执行公式/宏/活动 HTML。公开 Markdown 与编辑器支持 `asset:ID`，服务器保存时才是引用与授权的权威校验。

站点使用 `expected_version` CAS，所有者维护标题、描述、Logo、主题、品牌色、SEO 与分享图；公开页动态读取，元数据不能指向私有素材。

## 验证与备份边界

真实数据库校验位于 `cmd/app/assembly/media_integration_test.go`，默认 SQLite＋本地。PostgreSQL 使用既有 `KNOWLEDGE_CORE_NOTIFICATION_TEST_DSN` 可销毁测试库；S3 使用隔离实例：

```bash
KNOWLEDGE_CORE_MEDIA_TEST_S3_ENDPOINT=127.0.0.1:9000 \
KNOWLEDGE_CORE_MEDIA_TEST_S3_ACCESS_KEY=test-owner \
KNOWLEDGE_CORE_MEDIA_TEST_S3_SECRET_KEY=test-only-password \
go test ./cmd/app/assembly -run TestMedia -v
```

测试创建并清理独立随机桶；这个测试入口限定本地明文测试实例，不用于生产凭据。浏览器用例 `web/tests/integration/media.spec.ts` 使用独立 HTTPS/临时 SQLite 和临时字节目录，包含超过普通 JSON 上限的上传、文本修改、Range、引用保护与站点图片。

SQLite `backup` 默认在离线独占维护屏障下形成 SQL＋实际所需字节＋SHA-256 清单，`restore` 校验后恢复到真正空的数据库与本地/S3 后端；正常失败释放屏障并回收本次文件。旧 SQL-only 路径须显式 `--sql-only`，仍不含附件且不是完整恢复备份。密钥独立保护，不进入普通归档。操作顺序、界限、失败重试及 PostgreSQL 外部维护流程见 [协调备份恢复](backup-restore.md)。禁止在线手动清理内部对象或修改引用表。本地/独立 S3 恢复、实际 HTTPS 与外部未验项见 [逐项验收](backend-workspace-acceptance.md)，部署步骤见 [运维说明](deployment-workspace.md)。
