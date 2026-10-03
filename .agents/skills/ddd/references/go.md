# Go 实现约束

## 依赖

domain 仅依赖标准库；contracts 只定义稳定 DTO 和接口。application 依赖本上下文 domain、contracts、端口及其他上下文 contracts；infrastructure 实现端口。HTTP 只能通过 application 和 contracts 调用用例，不能调用仓储、引用领域对象或拼装事务。

cmd/app/assembly 是精确的装配例外：允许创建绑定事务的具体适配器，不包含权限矩阵、状态机或业务 SQL。技术工具与配置不必套用 DDD 分层。

## 状态和接口

聚合私有字段，提供有业务意义的方法及复制快照。领域标识、状态、用途和角色使用命名类型；恢复也需要检查标识和结构。domain 不使用 JSON、binding 或 gorm 标签。应用 Command/Result、契约 DTO 与持久化 Row 独立定义。

输入应明确表达动作，不用五个 string 位置参数表达不同业务含义。认证结果分开携带 SessionToken 与 CSRFToken，不拼接再拆分。部门 Create 与 Update 为独立用例，不通过 ID 是否为空猜测操作。

密码算法通过接口提供；Go 的 context 只传播取消与期限，不藏事务。单纯同步接口不必为了“异步”增加 goroutine。错误包含明确领域含义，infra 映射唯一冲突和不存在，HTTP 映射安全状态码。

SQL 可以加载祖先事实、执行原子租约、条件写入及约束，不允许动态构造业务表名。领域策略负责是否允许，仓储负责如何安全保存。

注释、日志、验证命令沿用 coding 与 AGENTS.md，不在此复制维护。

## 包职责与公开边界

| 包 | 可以出现 | 不应出现 |
| --- | --- | --- |
| domain | 私有聚合、验证构造、业务方法、事实事件、纯策略 | Gin、GORM、Redis、JSON/binding 标签、持久化事务 |
| application | 类型化 Command/Query/Result、领域调用、仓储/查询/UoW 端口 | SQL、数据库锁语法、SMTP 或密码算法实现 |
| contracts | 复制的请求/结果、稳定上下文协作接口 | 领域别名、聚合、数据库连接、HTTP/缓存类型 |
| infrastructure | 私有 Row、映射、SQL、锁、条件更新、技术适配 | 其他上下文内部对象和表、第二份权限矩阵 |
| HTTP | 格式解析、应用调用、响应转换、Cookie | 业务事务、领域实体构造、手动轮换会话 |

技术限流由 middleware 封装 Redis；handler 使用限流组件，不接收 Redis 类型。
技术组件不必伪装成领域上下文。例外必须准确说明包与用途，不能用“基础设施都可以”
放开跨上下文业务表查询。

## 类型化用例示例

```go
type TransferCommand struct {
    ActorID, OrganizationID, MembershipID string
    AuthTime int64
}
```

调用方用字段名说明语义，不使用位置容易混淆的 user/org/target 三个 string。
边界校验标识格式，事务校验实际归属；名字和邮箱规范化各有唯一负责者。
认证结果包含独立 SessionToken/CSRFToken，不用分隔符拼接、不将摘要当原文返回。
内部仓储接口可使用领域聚合，公开用例输入输出和上下文 contracts 不能泄漏它们。

## 明确事务端口

```go
type Transaction struct {
    Accounts AccountRepository
    Sessions SessionRepository
    Emails notification.EmailQueue
}
type UnitOfWork interface {
    Within(context.Context, func(Transaction) error) error
}
```

回调只能使用 tx 内端口执行需要原子提交的读写。不能调用服务字段上的根仓储来保存，
不能在回调结束后保留 tx 端口继续使用。绑定实现置于 `cmd/app/assembly` 或本上下文事务适配器，
使用数据库事务和 GORM 映射，不让业务服务 import GORM。

读接口与写仓储分别设计；分页需要固定上限与稳定排序。返回列表时复制切片、指针和 map。
分批显示补齐不应 N+1，遇到缺失或不可用必须明确失败，不能默默返回零值个人资料。

## 检查与测试能力

AST/类型检查可证明特定依赖和公开签名没有越界，并发现静态表引用；它不能理解完整
业务语义、任意字符串生成或所有反射。新增表必须登记所有权；不要靠拼表名规避检查。
故意违规样例应隔离，验证规则确实拒绝，而非只断言文件存在或扫描关键词。
并发测试应设置可控竞争点并检查最终状态；测试仓储必须真实绑定同一事务，不能用
只返回 nil 的假 UoW 声称验证回滚。必要单元替身只验证端口协作，不能代替数据库性质。
