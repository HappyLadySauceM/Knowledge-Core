# 已批准后端计划执行记录

原批准范围和验收以 `plans/backend-workspace.md` 及审核通过消息为准。本文件仅记录事实，不改写范围。

## 已完成里程碑（7/7）

1. **真实会话、内容与组织**：同源/安全 Cookie/CSRF、登录登出/邀请、组织、文档/历史/提案/公开快照已真实接入。并发编辑与退出缓存隔离通过。
2. **本地/S3 附件与完整站点**：稳定 ID、字节代次、额度/暂存、CAS、受保护 Range、引用/公开保护、站点素材完成。本地/S3、SQLite/PostgreSQL、race 与浏览器检查通过；第 7 步已完成完整备份。
3. **三协议连接与独立 Agent**：用途隔离凭据、配置版本/引用、受限出站、真实 Eino 三协议适配、管理页与组织组合展示完成。受控 HTTP 不等于厂商联调；SDK 兼容补丁见 `third_party/eino-claude/PATCH.md`。
4. **Task/Run/Schedule**：共享有界 SQL 队列、租约/fence、幂等工具/审计、取消/重试、原发起者、产物与显式文件导入、真实一次/日/周计划完成。实际 Eino HTTP 工具循环、SQLite/隔离 PostgreSQL、race、5 项 HTTPS 用例通过。内容分别保留人类与 Agent 署名。
5. **群聊与全链来源**：2026-10-17 已满足整步验收并调用 `plannotator_mark_done(5)`，goal `step-5` complete。
   - 私群、独立人类/Agent、群主/公告/参与者、固定文档修订与附件、回复/提及、分页与单调读游标、群管理及刷新恢复真实持久化；管理员无私群旁路。
   - Agent 回复复用相同 SQL 容量/租约/fence，固定上下文、无业务写工具、不递归自回复；状态、原发起者/群主停止与新 attempt 重试真实接入。
   - 消息转任务只打开明确委托表单；服务器固定消息/修订与来源，输出继承群限制，禁止公开；读取/提交/历史/列表/重试均复核来源，撤权在模型调用前或在途后均阻止迟到提交。
   - 群级置顶最多一个文档、合计十条文档/附件。固定文档修订、稳定附件 ID、群版本 CAS、引用/审计原子提交；置顶不授额外读取权限。Agent 固定可读置顶资料；已开跑上下文不随置顶变更而漂移。
   - content/media 保存单调来源及独立修订/提案/发布槽，编辑、恢复、提案接受、附件覆盖或导入不能洗掉来源；旧公开快照不随群源草稿改变。
   - SQLite/隔离 PostgreSQL 回归证明审计失败整体回滚、容量拒绝无部分消息、双人 CAS、固定上下文、私群外管理员不枚举/读取、取消后旧 worker 不落库、在途停用 Agent / 移除原始人类不提交、引用保护与来源继承。新 PG 置顶表使用与既有 collaboration 主键一致的 TEXT，不修改历史迁移。
   - 最终门禁：`just api` → PostgreSQL 启用的 `just verify` → assembly/agent/execution/collaboration/content/media race → diff 检查，全部通过。前端 lint、typecheck、76 单测、生产 build 与 7 项真实 HTTPS Playwright 全部通过（含两 Agent 回复、停止/重试、消息转任务、置顶与文件删除保护）。

6. **领域知识、Skill 与真实提炼**：默认审核、知识/Skill 不可变版本、维护/反馈/历史恢复、固定 Agent Skill、实际模型提炼、站点 Agent/群授权与持久安静窗口、保守自动策略及同事务审核完成。各批证明与最终门禁见下文第 6 步记录。

7. **协调备份、空环境恢复与完整验收**：离线维护/后台屏障、实际 SQL/对象代次及 SHA 清单、空本地/S3 恢复、失败回收与独立密钥保护、生产演示依赖清理、部署/PG 等价流程完成；实际 PG/Redis/S3 后端检查、两种字节后端各 8 项 HTTPS 均通过。逐项通过/未验边界见 `docs/backend-workspace-acceptance.md`。

## 当前限制（不算通过）

- 任务使用明确固定目标/参考，不宣称全库语义检索。知识/Skill 使用固定授权版本。自动策略只处理可证明的首条原话，既有知识和不确定内容仍须人工审核。
- 失去租约的执行检查操作记录后明确失败，由人检查并新建重试；不任意自动回放模型，不承诺 exactly-once 请求。
- 真实厂商凭据未提供，真实厂商调用未联调。第 7 步实际独立 Redis/PG/S3 及 S3 浏览器均已通过；生产 SMTP/OAuth、公网部署/保险库、部署自身 PG 灾备和真实断电未验证。
- 完整 SQLite 备份是明确离线流程，不宣称在线热备；主密钥必须独立保护，普通归档不含它。显式 `--sql-only` 仍不是完整恢复备份。

## 各阶段批次历史与最终记录

6. 领域知识、Skill 与真实提炼：已完成；以下各批记录保留其当时状态，最终验收见末条。
   - 已新增 `internal/knowledge/domain/`：领域/别名/维护人及默认审核、不可变知识正文版本、候选 CAS 与显式“知识已生效/Skill 待审”、独立 Skill 修订与停用/恢复。知识与 Skill 的正文修订和元数据 CAS 分离，来源追加不回写历史正文。
   - 领域行为检查覆盖快照隔离、精确别名/归档、双人决定冲突、重复结论不增正文版本、部分审核不重写知识、Skill 单独修改/驳回、未知/冲突需人工确认、自动策略全部服务端前提及未决问题、超 512 KiB 候选保留但不可写入 Article、恢复旧指令创建新修订。
   - 本批门禁通过：`just api` → `just verify` → knowledge/architecture race → diff 检查；前端 lint、typecheck、76 单测、build、7 项真实 HTTPS Playwright 全部通过。该批没有新 SQL 或厂商联调，不能将领域校验等同于 PostgreSQL 新事务或真实提炼通过。
   - 已落地追加迁移 SQLite `018_knowledge_review.sql` / PostgreSQL `knowledge/023_knowledge_review.sql`、knowledge 自有仓储与 `KnowledgeWork` 显式同事务装配；实现领域/别名、候选登记/编辑/重定位核对/驳回、知识及 Skill 分阶段或原子审核。Article 创建/修订、不可变版本、来源关联、附件引用、候选与审计共用短事务；不调用模型、不占用外部字节操作。
   - 真实 SQLite/隔离 PostgreSQL 回归已证明：别名冲突整体回滚、群外管理员不能读取或枚举候选、审计失败不遗留业务/引用/来源、知识先应用后 Skill 审核不重复写文档、重复结论不新增正文/Skill 版本、独立编辑需显式人工合并、两个真实人类并发仅一次审核成功、原提炼者退群后管理员不能替代应用。候选修订/驳回也保留 CAS 与审计原子性。
   - 审核事务批门禁全部通过：`just api` → PostgreSQL 启用的 `just verify` → assembly/knowledge/collaboration/content/media race → diff；前端 lint/typecheck/76 单测/build/7 项真实 HTTPS Playwright。PostgreSQL 使用独立临时容器，不复用用户数据；该批未联调 Redis/S3/真实厂商。
   - 知识/Skill 查询、来源、分页历史、CAS 停用/恢复及手工 Skill 维护已落实到应用用例和仓储；恢复追加新正文版本，不重指针或改写历史，独立 Article 编辑需要显式确认和双版本校验。新增 SQLite `019_knowledge_feedback.sql` / PG `knowledge/024_knowledge_feedback.sql`：每人每修订同类反馈幂等，有用计数不重复；纠错只生成带来源的待审候选，反馈/候选/引用/审计同生效，绝不直接改正式知识。
   - 文件引用列表已绑定知识消费方描述，当前来源失效时隐藏知识/候选/Skill 的 ID 与标题。修正 Article 引用说明未检查草稿/引用槽群来源的漏项，说明读取使用无变更锁的独立仓储方法；知识目录屏障先于引用中的 Article 锁。来源关联不重复存相同证据，单资源上限 200 条独立关联/200 条唯一消息，超限保持候选而非静默截断。
   - 生命周期批门禁全部通过：`just api` → 隔离 PostgreSQL 启用的 `just verify` → assembly/knowledge/content/media/collaboration race → diff；前端 lint/typecheck/76 单测/build/7 项真实 HTTPS Playwright。新增真实 SQLite/PG 证明知识与 Skill 历史不被恢复覆盖、反馈不改正式版本、审计失败不半提交、来源隐藏不能通过文件引用旁路。该批仍未联调 Redis/S3/真实厂商。
   - 后续批已补完整跨群当前读者证明：原有群交集∩当前 Article 权限逐人验证新增消息及引用权限；同群成员但私有证据仍拒绝。私有普通成员非读者，私有管理员仍是读者且不能绕过新群；原始提交者文档权限撤销时阻断审核。无法证明或没有旧群范围时保持待审，审计失败不半提交来源/正文/决定。
   - 审核/维护/历史/反馈 24 个 HTTP 操作及真实知识前端已接入；候选人工录入、修改、重定位/重新核对、驳回、分阶段批准，知识/Skill 搜索、来源、历史、反馈与 CAS 停用/追加恢复均消费真实 API，不运行 DemoStore。恢复先固定可核对的当前 Article，不随轮询/缓存变更替换基线；并发编辑产生 409，保留选择并要求重新读取确认。
   - 新真实 HTTPS 用例已跑通真实群消息→人工候选→知识先应用→Skill 延后（Article 不重复修订）→反馈幂等/纠错候选→停用/恢复→历史追加，且证明并发独立编辑不能被恢复静默覆盖。自动提炼仍明确不可用，不把人工候选说成模型产出。
   - 人工工作区批全部门禁通过：`just api` → 隔离 PostgreSQL 启用的 `just verify` → assembly/knowledge/collaboration/content/media race → diff；前端 lint/typecheck/76 单测/build/8 项真实 HTTPS Playwright。Swagger 使用既有 `BaseResponse` 和 `/api/v1` 基础路径，未手改生成物。该批未联调 Redis/S3/真实厂商。边界与 API 见 `docs/knowledge-workspace.md`。
   - 仍须实现持久真实提炼与 10 分钟安静窗口、Agent Skill 固定版本、完整读者兼容及真实讨论闭环。因此不标记第 6 步；人工审核工作区交付不等于真实提炼交付。
   - Agent 已接最多 10 个实际 Skill 选择，保存时检查当前权限/启用；Agent 列表过滤不可读 Skill ID。新增 SQLite `020_agent_skills.sql` / PG `agent/025_agent_skills.sql`，配置与不可变配置历史同存 ID；Skill 固定上下文通过知识公开契约绑定调用者 SQL 事务，平台任务/回复快照固定 Skill/知识/文档版本、来源与附件代次。元数据 DTO 展示引用版本，不回传凭据。
   - Skill 更新不漂移旧执行；当前停用、归档、来源失效或新限制阻断读取、下一次模型调用和工具提交，产物继承来源且不能洗白发布。模型调用前新增平台 guard，工具仍受原委托/目标/fence 限制。修正 Runtime 捕获与配置写入的锁顺序为连接→Agent，并锁后复核预读，避免并发配置互等。
   - 新 SQLite/隔离 PostgreSQL + 实际 Eino HTTP 用例验证固定版本、源继承、私群外管理员隐藏 Skill ID/拒绝选择和读执行、排队停用与在途停用无提交；真实 HTTPS 浏览器验证配置选择→实际模型确认固定版本→私有草稿→拒绝公开。整批门禁已全部通过：`just api` → PostgreSQL 启用的 `just verify` → assembly/knowledge/agent/execution/collaboration/content/media race → diff；前端 lint/typecheck/76 单测/build/8 项真实 HTTPS Playwright。临时 PostgreSQL 独立于用户数据，Redis/S3/真实厂商本批未联调。仍未标第 6 步完成：真实提炼及站点 Agent/群安静窗口仍待完成。后续批已完成跨群读者兼容与内置 Skill 注册，门禁结果另见下条。
   - 内置三项 Skill 使用固定 ID/不可变首版，真实查询分页/搜索/历史/配置与执行快照直接消费，不伪装可变 SQL 数据；修改/停用/恢复和伪造快照拒绝。SQLite/隔离 PostgreSQL 已覆盖注册表+组织数据分页边界及跨群兼容、私有证据、原提交者撤权、审计回滚；整批门禁已通过 `just api` → PostgreSQL `just verify` → assembly/knowledge/content/collaboration/agent/execution/media race → diff，前端 lint/typecheck/76 单测/build/8 项真实 HTTPS Playwright（含内置只读与历史）。本批 Redis/S3/真实厂商未联调；第 6 步仍待持久真实提炼与安静窗口，不提前标完。
   - 提炼基础批：已实现仅人类消息的有界、固定修订来源窗口（最多 50 条/256 KiB），与消息写入共享群边界行锁；Agent 回复不会改变最后人类时刻。站点统一 Agent、群主显式后台授权人、提炼状态/游标已有领域与实际 SQL/CAS/审计用例，尚未开放 HTTP/页面或接模型作业/调度器，因此不声称自动提炼可用。新迁移为 SQLite 021–022、PostgreSQL 026–027。SQLite/隔离 PostgreSQL 已证明设置权限/CAS/审计回滚、窗口最早优先/游标不跳过、伪造正文与移出群后固定窗口拒绝；全批 `just api` → PostgreSQL `just verify` → assembly/knowledge/collaboration/agent/execution race → diff，前端 lint/typecheck/76 单测/build/8 项真实 HTTPS Playwright 全部通过。Redis/S3/真实厂商本批未联调；继续接共享队列和结构化提炼。
   - 持久提炼批已接共享队列及三协议执行链：站点 Agent、群主显式安静窗口授权、后台定时扫描、固定人类消息窗口、结构化候选、状态/游标/审计与真实页面均已接入。扫描分页遍历超过 100 个窗口，前序空闲/失效群不阻塞后序；域名/别名只精确匹配固定目录，保留片段证据，禁止群 ID 冒充消息，候选及 Skill 额外来源、附件引用同事务维护。
   - 真实 HTTPS 在同一知识会话完成讨论→配置提炼→手工执行→模型候选→显式审核→知识/Skill v1→Agent 固定引用→真实工具草稿。提炼流程并入知识用例，避免独立用例共享全局数据及重复登录耗尽真实账号限流；未修改生产限流。SQLite/隔离 PostgreSQL 已证明 10 分钟边界、游标、重复拒绝及 102 个已开启窗口后的公平扫描。`just api`→PostgreSQL `just verify`、assembly/knowledge/execution/collaboration/agent/content/media race，前端 lint/typecheck/76 单测/build/8 项完整 HTTPS 用例全部通过。首次 PG 门禁因临时端口未启动失败，独立容器改用 44625 后完整重跑通过。真实厂商、Redis/S3 本批未验证。
   - 第 6 步仍不标完成：领域自动应用策略尚未接入实际审核事务，当前模型候选一律人工审核。下一批补受限自动策略及其失败原子性验收，然后进行整步核验。
   - 最终受限自动策略已接实际审核事务：默认审核、仅知识自动/Skill 延后、知识＋规范 Skill 自动；仅对固定单条人类原话、精确领域及空知识基线（包含隐藏/停用知识计数）放行，原提炼人须具备当前维护权。任何推断、旧知识、未决问题、额外来源、自编自动 Skill 指令或版本变化均保留人工审核，不提升权限、不自动发布、不为 Agent 自动授权。
   - SQLite/独立 PostgreSQL 已证明三策略、未知推断不应用、原人类无维护权不应用、最终失败时候选/知识/Article/Skill/来源/游标全部回滚、知识自动后的 Skill 延后不重复改 Article。群页提供明确提炼链接，带入群而不自动排队；真实 HTTPS 已新增验证。
   - 完成审计后补正：真实模型候选登记时按同领域/结论/适用范围关联当前可读知识基线，审核写屏障内再次关联避免两个无基线候选先后批准重复建档；未解析的 duplicate 拒绝新建。新增实际 Eino 三轮不同消息、差异证据、先提炼后审核/已有知识后提炼、重复来源审计失败回滚，以及真实 HTTPS 重复讨论→提炼→审核→版本不变回归。只追加来源，不增 Article/知识/Skill 版本；SQLite/独立 PG、完整 Go 门禁及相关 race、前端全部门禁与 8 项 HTTPS 重跑通过，独立定点复核 Approve。
   - 第 6 步最终门禁全部通过：`just api` → PostgreSQL 启用 `just verify`，assembly/knowledge/execution/collaboration/agent/content/media race，前端 lint/typecheck/76 单测/build/8 项真实 HTTPS Playwright。真实厂商凭据缺失，Redis/S3 本批未重跑，不列为通过。详情与自动策略保守边界见 `docs/knowledge-workspace.md`。
7. 协调备份、空环境恢复、部署与全量验收：已完成；以下基础批保留当时状态，最终记录见末条。
   - 采用明确离线维护屏障：SQLite 服务从开库前至后台停止/连接关闭后持有共享 OS 文件锁；备份要求独占锁，服务存活时或另一次维护时立即拒绝。锁文件保留 inode，数据库目录经规范化，拒绝数据库符号链接；维护期间也不能启动新服务。PostgreSQL 不误用此锁或 SQLite 命令。
   - 已验证真实子进程共享/独占互斥、正常关闭后释放、启动失败后释放；失败测试发现并修正媒体适配器 typed-nil 清理崩溃，只有构造成功才接管资源。
   - 此基础批 `just api` → `just verify`、database/svc/app race，前端 lint/typecheck/76 单测/build/8 项真实 HTTPS 全部通过。本批未重跑 PostgreSQL/Redis/S3 或真实厂商。当时尚未复制对象或实现恢复，仅为基础批，后续已补齐如下。
   - 完整归档/恢复已交付：实际一致 SQL、活跃附件与已校验暂存对象、有限/严格清单与 SHA、清单和数据库所需代次双向核对、拒绝符号链接/非空目标、对象优先与数据库不可覆盖发布、正常失败清理及维护锁释放。普通归档不含主密钥，SQL-only 明示非完整。恢复支持独立空本地根或独立空 S3 桶，不依赖桶地址/未知版本策略。
   - 实际本地与 S3 空恢复、缺失/损坏/漏清单/注入失败回收及引用保护通过；源 S3 字节移除后仍能由归档恢复。独立提供原密钥后，恢复前排队的任务经真实 Eino HTTP 读→写一次完成，保留署名及操作记录。
   - 生产 Provider/Modal 已清除演示 Store、角色与场景依赖，原型 hook 隔离；保留真实会话、导航缓冲与无障碍。Redis 真环境暴露旧故障测试依赖端口 0 超时分类的不稳定性，改成明确失败注入，不削弱成功/失败/取消与敏感维度断言，不改生产行为。
   - 最终完整门禁：先 `just api` 再真实独立 PostgreSQL/Redis/S3 的 `just verify`，app/svc/assembly/database/ephemeral/media/execution/knowledge/collaboration/agent race 全部通过；前端 lint/typecheck/76 单测/完整生产 build，本地字节与独立 S3 字节各 8 项真实 HTTPS Playwright 全部通过，`git diff --check` 通过。
   - 独立只读审查发现对象目录项应先于完成清单持久化，已修正并重新执行后端完整门禁/race/S3 浏览器；复核 Approve，无新增发现。仅清理停止本次独立测试容器/桶，未操作既有其他环境。
   - 部署/初始化/同源 HTTPS/模型密钥/队列取消/提炼/升级回滚及 PG 等价停写恢复见 `docs/deployment-workspace.md`、`docs/backup-restore.md`；逐项结果及外部未验项见 `docs/backend-workspace-acceptance.md`。真实厂商、SMTP/OAuth、公网部署/保险库、部署自身 PG 灾备/真实断电未验，绝不记为通过。
