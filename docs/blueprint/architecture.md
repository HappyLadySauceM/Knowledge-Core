# 架构蓝图

本文定义目标限界上下文、跨上下文契约、存储抽象与方言能力矩阵、运行时假设、迁移策略与架构检查
演进方向。产品意图见 [产品蓝图](product.md)，Agent 与媒体细节见
[Agent 协作蓝图](agent-collaboration.md) 与 [内容与媒体蓝图](content-media.md)。

内置 Eino 的任务委托、附件存储与前端目标行为以 [文档与任务架构](document-agent-workspace.md) 为准。SQL 保存文档与附件元数据，本地或对象存储保存附件正文，Agent 不直接读写底层存储。外部 MCP 为后续扩展。

## 目标上下文

沿用 Go 模块化单体与 domain / application / contracts / infrastructure 分层。默认单进程运行，
身份、组织、内容、通知、Agent、媒体共享同一个 SQL 数据库，各自拥有模型与表。

| 上下文 | 定位 | 状态 | 自有表 |
| --- | --- | --- | --- |
| identity | 通用子域：账号、凭据、会话、操作令牌、外部身份 | 已实现 | users、password_credentials、external_identities、sessions、action_tokens |
| organization | 支撑子域：组织、成员、部门、邀请、所有权 | 已实现 | organizations、memberships、departments、membership_departments、organization_invitations、organization_topologies |
| content | 核心子域：文章、版本、提案、发布快照、站点设置 | 已实现 | content_articles、content_revisions、content_proposals、content_site |
| notification | 通用子域：模板邮件与投递 | 已实现 | email_outbox |
| agent | 核心子域：成员型 Agent、提示词与角色配置、模型提供方、凭证 | 未实现 | 待建模 |
| media | 核心子域：文件与图片资产、引用关系、配额 | 未实现 | 待建模 |
| audit | 技术支撑 | 已实现 | audit_events |

两点定位判断需要固化，避免后续反复：

- **平台 MCP 不新建上下文**。对外工具接口是 agent 上下文的入站适配器，与 HTTP 适配器同级；
  它调用 agent、content、media 的应用用例，不持有独立业务规则。若为它建立上下文，会把「工具
  编排」误当成业务能力，并制造出第二份权限判断。
- **媒体是独立上下文而非内容域的附属表**。文件有独立的生命周期（上传、去重、引用、孤儿清理、
  配额），且被 Agent 与人类共同使用；若并入 content，内容聚合会被文件元数据污染。

## 依赖方向与契约

跨上下文只保存标识、只通过契约读取，不使用跨上下文物理外键。当前已有的契约只有两个，其余按
需求补齐；不创建无消费者的契约。

```mermaid
flowchart LR
  HTTP[HTTP 适配器] --> CA[内容应用]
  HTTP --> AA[Agent 应用]
  MCP[平台 MCP 适配器] --> AA
  MCP --> CA
  AA --> OC[组织成员契约]
  AA --> CC[内容读写契约]
  CA --> OC
  CA --> MC[媒体引用契约]
  MA[媒体应用] --> OC
  MA --> AC[Agent 凭证契约]
  OC --> OI[组织适配器]
  CC --> CI[内容适配器]
  MC --> MI[媒体适配器]
```

| 契约 | 提供方 | 消费方 | 状态 | 作用 |
| --- | --- | --- | --- | --- |
| `organization/contracts` 成员读取 | organization | content | 已实现 | 同事务读取活跃成员与有效角色 |
| `organization/contracts` 初始化 | organization | identity | 已实现 | 同事务创建初始组织与所有者 |
| `content/contracts` 文章读写与提案 | content | agent、media | 未实现 | Agent 与媒体操作内容的唯一入口 |
| `media/contracts` 引用登记与解析 | media | content、agent | 未实现 | 内容引用媒体、引用计数与孤儿判定 |
| `agent/contracts` 凭证校验 | agent | media、MCP 适配器 | 未实现 | Agent 凭证的有效性与能力范围 |

契约的设计约束：返回复制快照而非实体；不返回聚合；不暴露基础设施类型；消费方的写决策必须在
提供方的事务内复核（沿用现有 `MembershipReader` 的做法）。

## 存储抽象与方言能力矩阵

抽象的分层结论：**方言差异下沉到基础设施适配器与既有 `pkg` 技术包，应用层与领域层完全不感知
方言**。组合根按 `database.driver` 选择驱动，按 `cache.driver` 选择临时状态后端；业务代码不得
出现方言判断。

下表是目标状态，同时标注当前实现进度。SQLite 的单写者与 WAL 是简化并发原语的依据：写入天然
串行时，数据库级的锁升级为「立即写事务 + 条件更新」即可保持同样语义。

| PostgreSQL 能力 | 使用位置 | SQLite 等价或替代语义 | 现状 |
| --- | --- | --- | --- |
| 邮箱串行 advisory 事务锁 | `identity` 注册与确认 | 空写更新模拟行锁 | 已实现 |
| 部署级 advisory 事务锁 | `organization` 初始化校验 | 立即写事务串行化创建校验 | 已实现，单组织拒绝已有双方言测试 |
| `FOR UPDATE` 行锁 | identity、organization、content 加载 | 由 GORM 生成，SQLite 下退化为单写者串行 | 已实现 |
| `FOR SHARE` 共享锁 | organization 组织与成员读取 | 写事务由立即写锁保护；只读工作单元在 WAL 下保持一致快照 | 已验证独立连接的竞争与读取快照 |
| `REPEATABLE READ + READ ONLY` | organization 只读快照 | 仅 `READ ONLY`，WAL 读事务提供一致视图 | 已实现 |
| `SKIP LOCKED` 认领与清扫 | notification outbox | 单连接立即写事务 + 参数化当前时间 | 已实现 |
| `clock_timestamp()` | notification 租约比较与统计 | `strftime` 参数化当前时间 | 已实现 |
| `EXTRACT(EPOCH FROM ...)` | notification 积压统计 | `julianday` 差值换算毫秒 | 已实现 |
| `ON CONFLICT DO UPDATE` | identity 凭据与外部身份 upsert | GORM `clause.OnConflict` | 已实现 |
| 部分索引 | 两链迁移 | SQLite 支持部分索引 | 兼容 |
| `WITH RECURSIVE` | organization 部门祖先链 | UNION 固定行事实去重，Go 按父引用重建，最多 1024 个祖先 | **已实现并通过 SQLite/PG 验收** |
| PL/pgSQL 匿名块数据迁移 | PG 迁移 005 | SQLite 全新基础迁移已纳入最终约束，不重放 PG 历史数据变换 | 已核对 |
| `DEFERRABLE INITIALLY DEFERRED` 复合外键 | PG 迁移 002 | 双方言均支持延迟复合外键；SQLite 失败 COMMIT 后显式回滚 | 已验证 |

三条必须固化的规则：

1. **祖先链共用双方言实现**。已移除 ARRAY/ANY，保留领域层级策略及现有锁顺序。
   创建、移动、环路与外部目标拒绝、边界和审计回滚均有双方言回归。
2. **降级必须语义等价或有明确说明**。`FOR SHARE` 的降级改变的是并发读写行为，不是错误；蓝图
   要求把「组织读快照与成员共享锁在 SQLite 下的实际语义」写清楚，而不是默认忽略。
3. **禁止在应用层出现方言判断**。方言分支只允许出现在 `internal/<context>/infrastructure`、
   `pkg/database`、`pkg/ephemeral` 与组合根。

## 运行时假设

临时状态由 `pkg/ephemeral` 抽象，`Store` 提供 `Set`、`Take`（一次性消费）、`Allow`（原子固定
窗口计数）与 `Ping`、`Close`。内存后端是有界的键值存储，容量上限由 `cache.capacity` 控制。

| 主题 | 内存后端（默认） | Redis 后端（可选） |
| --- | --- | --- |
| 适用范围 | 单进程单实例 | 多副本或需要跨进程共享 |
| OAuth 流程与浏览器绑定 | 进程内，重启丢失 | 跨进程共享，按 TTL 过期 |
| 限流计数 | 进程内，重启清零 | 多副本共享同一计数 |
| 容量语义 | 超出容量返回容量错误，先清理过期项 | 由 Redis 内存策略决定 |
| 故障影响 | 进程重启后要求重新开始登录流程 | 依赖外部服务可用性 |

需要固化的决策：

- **重启丢失是可接受的**，因为丢失的只有 OAuth 流程状态与限流计数；会话与全部业务状态持久化在
  数据库。这条取舍必须写进运维说明，避免被理解为「会话也会丢」。
- **单实例假设必须显式校验**。当前实现没有阻止「内存后端 + 多副本」这一组合；蓝图要求启动时
  检测到多副本配置即拒绝启动或输出显著告警，因为该组合会让限流被副本数放大、OAuth 回调随机
  失败。这是安全边界，不是性能问题。
- **内存后端的限流不构成抗攻击保证**。它的目的是阻止误用与暴力尝试，不是抵御分布式攻击；需要
  该保证时必须切换 Redis 后端或前置反向代理。
- **探针名称已经动态化**，使用所选驱动名作为依赖标签；组合根不应再出现写死的数据库或缓存产品名。
- **内存后端需要遥测**。当前缓存埋点绑定 Redis 客户端，内存后端没有插桩，容量耗尽与拒绝计数
  无法观测；蓝图要求把埋点提升到临时状态抽象层，使两种后端产生同名指标。
- **连接池指标对 SQLite 意义有限**（连接数固定为 1），应避免让运维据此误判容量。

## 迁移策略

当前存在两条独立迁移链，这是最容易产生长期分歧的位置，必须在实施新上下文前收敛。

| 维度 | SQLite 链 | PostgreSQL 链 |
| --- | --- | --- |
| 位置 | `sql/sqlite/`，扁平文件 | `sql/migrations/<domain>/`，按领域分目录 |
| 执行时机 | 应用启动时内嵌执行 | 独立 CLI 显式执行 |
| 并发保护 | 单连接 + 立即写事务 | 会话级 advisory lock |
| 校验表 | `schema_migrations(name, checksum)` | `schema_migrations(version, checksum, applied_at)` |
| 校验算法 | SHA-256 | SHA-256 |
| 当前版本 | `001_foundation`、`002_content`、`003_primary_identity` | `001`、`002`、`003`、`005`、`006`、`007` |
| 回滚 | 无 down 脚本 | 无 down 脚本 |

已确定的迁移约定：

1. 保留两条历史链，不重编号、不改写已应用脚本。两链编号独立，通过逻辑变更映射解释对应关系。
2. PG 的 `005` 历史数据转换不在新建 SQLite 库重放；其最终约束已在 SQLite 基础迁移体现。
3. 通过新增迁移修复真实差异。SQLite `003` 为非整数主键添加非空保护，先拒绝已有非法数据。
4. 按实际行为核对时间、外键、唯一性及检查约束，不要求方言类型名相同。PG `005` 已补上尝试次数上限，
   最终与 SQLite 的 `BETWEEN 0 AND 6` 一致。

详细映射和已验证行为见 [迁移文档](../../sql/migrate/README.md)。

SQLite 的 advisory lock 替代语义：以单连接串行加立即写事务保证迁移与写事务互斥；备份使用
`VACUUM INTO` 生成一致快照并拒绝覆盖已有文件；恢复采用「停应用、替换文件」而非复制运行中的
数据库与 WAL 文件。

## 架构检查演进

`tools/architecture` 通过表归属注册表、包定位规则与静态 SQL 检查保护边界。新增上下文与新的
技术包必须同步登记，否则检查要么漏检、要么误报。

| 检查点 | 当前状态 | 新增能力后的要求 |
| --- | --- | --- |
| 表归属注册表 | 仅登记既有上下文与审计的表 | agent 与 media 的表必须登记，未登记表被 SQL 引用即判违规 |
| 包定位规则 | 只识别 identity、organization、notification 与 `pkg/audit` | agent、media 加入识别范围，否则其领域与适配器约束不生效 |
| 事务装配例外 | 仅组合根与 assembly | 保持不放宽；MCP 适配器不得直接绑定事务 |
| 依赖方向 | 跨上下文只能导入 contracts | agent、media 与 content 的契约必须落在各自 `contracts` 包 |
| 静态 SQL 与表名所有权 | 只允许在基础设施与审计适配器执行 | 媒体存储端口若落在 `pkg`，必须设计为不执行业务 SQL 的技术包 |
| 领域私有状态 | 领域结构禁止导出字段与 ORM 标签 | agent 与 media 的领域模型必须遵守同一约束 |

必须避免形成检查盲区：新上下文未纳入定位规则时，其领域泄漏与表所有权违规不会被发现，检查会
「因为不认识这个包」而静默通过。因此**登记新上下文与新增业务表是每个新上下文的首个提交内容**，
不是收尾工作。

## 待决架构问题

| 编号 | 问题 | 影响 |
| --- | --- | --- |
| A1（已决定） | 双方言共用 UNION 递归查询，并按父引用重建 | 已完成部门模块验收 |
| A2（已决定） | 保留两条历史链，用映射核对最终行为 | 不生成 SQL、不重编号 |
| A3 | 平台 MCP 的传输形态（本地进程 / 远程 HTTP）与鉴权载体 | Agent 凭证模型 |
| A4 | 媒体存储端口落在 `pkg` 技术包还是 media 基础设施层 | 架构检查的例外范围 |
| A5（已验证） | 保留 WAL/可重复读快照与现有写保护，不新增应用锁 | 独立连接写入提交后，读取快照仍保持一致 |
| A6 | 内存后端的容量与过期策略是否需要持久化落盘 | 重启体验与磁盘占用 |
