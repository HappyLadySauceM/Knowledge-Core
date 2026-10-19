# 已批准工作区计划验收记录

日期：2026-10-18。范围为 `plans/backend-workspace.md` 七步；不把缺少外部凭据的项目算通过，也不把受控 HTTP 当作真实厂商联调。完整部署与恢复步骤见 [部署](deployment-workspace.md)、[备份恢复](backup-restore.md)。未执行生产部署、提交或发布。

## 逐项结果

| 验收项 | 结果 | 证据/边界 |
|---|---|---|
| 安全会话、CSRF、登录退出、私有缓存清理 | 通过 | 真实 Go＋临时 SQLite＋HTTPS 浏览器；未降级 Cookie/限流 |
| 两会话正文 CAS、保留本地稿、提案元数据/署名、草稿与公开快照隔离、撤回 404 | 通过 | `web/tests/integration/content.spec.ts`；后端 content/assembly 回归 |
| 真实组织/部门/成员与完整站点设置 | 通过 | 组织与素材浏览器用例，真实服务端权限 |
| 本地/S3 上传、覆盖 CAS、Range、额度/失败暂存、引用删除/转私有保护 | 通过 | SQLite/独立 PG/S3 Go 集成及两种字节后端的真实 HTTPS 用例 |
| 三协议工具调用/结果、流结束/取消/限长、错误脱敏、出站限制 | 通过（受控协议） | 实际 Eino SDK 对受控 HTTP；固定版本与 Claude 补丁见 `docs/agent-models.md` |
| 独立 Agent、密钥用途隔离、配置版本与固定执行、停用阻断 | 通过 | Agent Go/race 及真实配置浏览器用例；密钥不回传 |
| Task/Run、工具与真实计划、取消/租约/fence/幂等/容量/崩溃后操作检查 | 通过 | 实际 Eino 工具循环、SQLite/PG/race 与 `execution.spec.ts`；不自动整轮重跑 |
| 生成附件显式导入、失败/冲突有权限产物 | 通过 | 真实工具与独立导入用例；不把文本冒充二进制 |
| 私群、人类/Agent 参与者、置顶固定修订、消息/回复/提及/分页/读游标 | 通过 | 真实群聊浏览器及 SQL 集成；管理员无私群旁路 |
| Agent 共享队列、无业务写授权/自回复循环、停止/重试、在途撤权 | 通过 | `replies.spec.ts` 及真实模型回归；保存原始人类委托与固定上下文 |
| 消息转任务明确动作、来源不洗白、标题/历史/结果/引用受限 | 通过 | 显式表单、群源草稿拒绝发布、撤权后阻断旧读取/重试/迟到提交 |
| 知识/Skill、候选/反馈/来源/历史/追加恢复、双人审核与审计失败原子回滚 | 通过 | knowledge 实际 SQLite/PG 集成与 `knowledge.spec.ts`，分阶段 Skill 不重复改 Article |
| 手工/10 分钟持久安静窗口提炼、游标去重、公平扫描、结构化证据 | 通过 | 实际 Eino HTTP、102 个窗口回归、浏览器讨论→提炼→候选→审核 |
| Agent 固定知识/Skill 版本及当前来源复核 | 通过 | 真实提炼→知识/Skill→Agent→工具草稿；停用/撤权无越权提交 |
| 默认审核与受限自动策略 | 通过 | 三策略及失败同事务回滚；仅可证明首条原话自动，其余人工；不自动发布/自动授权 |
| SQLite 维护/后台屏障、被引用/已校验暂存对象清单、实际字节与 SHA | 通过 | `cmd/app/backup_archive_test.go`、跨进程锁测试；离线，不是在线热备 |
| 空环境本地/S3 恢复、非空拒绝、损坏清单/漏代次/失败回收 | 通过 | `backup_archive_test.go`、`backup_s3_test.go`；S3 源对象删除后仍由归档实际字节恢复到独立空桶 |
| 恢复后元数据/引用及真实任务 | 通过 | 恢复正文/附件/暂存，引用仍阻止删除；独立供给主密钥后真实 Eino 读→写一次提交 |
| 密钥独立保护 | 通过（实现/受控恢复） | 普通归档不含部署主密钥/明文模型口令；恢复测试独立提供原密钥。实际运维保险库另行部署 |
| 生产 DemoStore/PreviewControls/演示状态依赖清理 | 通过 | 真实 Provider 无演示身份/状态，原型 hook 隔离；生产 Modal 独立，保留无障碍与未保存缓冲 |
| 同源 HTTPS、配置/初始化/队列/提炼/升级回滚与 PG 等价维护文档 | 通过（文档/受控 HTTPS） | `deployment-workspace.md`、`backup-restore.md`；不声称替用户部署公网服务 |

## 最终门禁

- `just api` → `just verify` 全部通过（含 API 生成、tidy、vet、test、fmt）。本次实际启用独立 PostgreSQL、Redis 与 S3，而非将跳过记为通过。
- `go test -race ./cmd/app ./cmd/app/svc ./cmd/app/assembly ./pkg/database ./pkg/ephemeral ./internal/media/... ./internal/execution/... ./internal/knowledge/... ./internal/collaboration/... ./internal/agent/...` 通过；此前 content 并发包亦已通过。
- 前端 lint、typecheck、76 个单元测试、完整 `pnpm build` 通过。
- 本地字节：8 项真实 HTTPS Playwright 全部通过；显式独立 S3 测试桶：同样 8 项全部通过。两次均使用真实 Go、全新临时 SQLite、内存临时状态与真实受控模型 HTTP，无生产数据或 fixture 身份。
- 独立只读复核发现对象文件名持久化顺序问题，已在完成清单前同步 `objects/` 目录；复核确认关闭，无新增发现。修复后重跑后端完整门禁/race 及 S3 浏览器通过。
- Redis 首次实际运行暴露旧故障测试依赖端口 0 拨号超时分类的不稳定性；改为明确连接失败注入，保留真实 Redis 成功路径和全部失败/取消/敏感维度断言，不修改生产度量或限流。
- 首次完成审计指出真实模型重复候选未关联已有知识的缺口；已补提炼登记时关联和审核屏障内二次关联，未解析重复候选禁止新建。实际 Eino 三轮不同消息覆盖先提炼后审核及已有知识再提炼，两次重复只追加来源，Article/知识/Skill 版本均不增加，审计失败不部分保存。新增浏览器真实重复讨论→提炼→审核→来源追加及固定 Skill v1 验证。补正后 SQLite/独立 PG 的 `just api`→`just verify`、assembly/knowledge/content/collaboration/execution race、前端全部门禁/8 项 HTTPS 再次通过，独立定点复核 Approve；本补正不改字节适配器，未重跑 S3/Redis，沿用前述实际通过记录。
- `git diff --check` 通过。本次独立测试桶及自建 PG/Redis/Minio 已清理停止，未停止已有其他容器。

## 未验证/跳过（不是通过）

| 项目 | 状态 | 原因/部署验收要求 |
|---|---|---|
| OpenAI、Anthropic、Gemini 真实厂商调用、计费/具体模型工具能力 | 未验证 | 未提供真实凭据；受控协议测试不能替代 |
| 实际 SMTP 邀请投递与外部 OAuth 账号授权 | 未联调 | 需部署邮箱/提供方配置和外部账号；本地权限/不可用路径已有测试 |
| 公网 DNS、真实证书、生产 Nginx/集群与实际保险库 | 未部署 | 本次仅本机真实 HTTPS；部署文档不是生产发布结果 |
| 部署自身 PG `pg_dump`/平台物理快照＋外部对象工具的灾备演练 | 未验证 | 已给等价停写/实际对象/校验/空恢复步骤；SQLite 恢复不冒充 PG 灾备 |
| 非 Linux 平台完整归档耐久性及真实断电 | 未验证 | 当前 Linux 真实文件/目录同步与跨进程锁回归；未做硬件断电测试 |

上述外部项目保留明确状态，不阻止本次已批准实现交付，也绝不据此宣称所有外部环境验收完成。
