# 身份与组织 API

完整交互式接口定义由 `/swagger/index.html` 提供。公开 HTTP 请求和响应 DTO 位于 `cmd/app/types/api/v1`，统一使用 `{code,message,data}` 响应信封。

## 网页认证

除 GitHub 回调外，所有写请求都要求先调用 `GET /api/v1/auth/csrf`，再将返回的 `data.token` 放入 `X-CSRF-Token` 请求头。浏览器还必须携带 `__Host-kc_csrf` Cookie，且 `Origin` 必须与配置的 `identity.web-base-url` 完全一致。认证写请求使用 `__Host-kc_session` Cookie；该 Cookie 仅由服务端读取，设有 `Secure`、`HttpOnly`、`SameSite=Lax` 和根路径属性。身份与组织响应带 `Cache-Control: no-store`。

账号注册分两步：`POST /api/v1/auth/register` 接受邮箱并排入验证邮件；邮件 GET 链接只打开网页，不消费凭证；网页随后提交 `POST /api/v1/auth/email-verification/confirm`，用一次性令牌、密码和显示名创建已验证账号。重复申请与已存在邮箱返回相同的受理响应。

登录使用 `POST /api/v1/auth/login`。成功时设置不透明会话 Cookie，并在 `data.csrf_token` 返回与 CSRF Cookie 相配的请求令牌。`POST /api/v1/auth/logout` 撤销当前会话，`POST /api/v1/auth/logout-all` 撤销全部会话。`GET /api/v1/users/me/sessions` 列出有效会话，`DELETE /api/v1/users/me/sessions/{id}` 撤销其中一个会话。

找回密码使用 `POST /api/v1/auth/password/forgot` 申请邮件，再以 `POST /api/v1/auth/password/reset` 提交令牌和新密码。成功后所有旧会话均失效。登录用户使用 `POST /api/v1/users/me/password` 修改密码，必须提供当前密码；`POST /api/v1/auth/reauthenticate` 轮换会话并刷新近期认证时间。

GitHub 登录由 `POST /api/v1/auth/github/start` 启动，`intent` 可为 `login`、`link` 或 `reauthenticate`。账号绑定和重新认证要求现有有效会话以及 CSRF 令牌。GitHub 回调固定为配置的 `/api/v1/auth/github/callback`，验证 state、浏览器绑定和 PKCE 后再登录、创建账号或绑定身份。邮箱冲突不自动合并。

## 组织与成员

`POST /api/v1/organizations` 创建组织并在同一事务建立唯一 owner；`GET /api/v1/organizations` 列出当前账号加入的组织。所有组织接口都从路径中的组织 ID 定位租户，服务端逐请求校验成员状态。

Owner 可以管理非 owner 成员、部门和邀请，并通过 `POST /api/v1/organizations/{organization_id}/ownership/transfer` 原子转移所有权；不能通过普通成员接口暂停、降级或移除 owner。Admin 只能管理普通成员、部门及普通成员邀请，不能修改 owner/admin 或授予管理员角色。active 普通成员可以退出自己的成员关系；owner 需先转移所有权。成员可属于多个部门；指定部门时必须同时指定其中一个主部门。移除或暂停成员会立即阻止后续请求。完整矩阵见 [领域设计](domain-design.md)。

邀请使用 `POST /api/v1/organizations/{organization_id}/invitations` 发起，由邮件发送七天有效的单次链接。受邀用户先登录已验证邮箱相同的账号，再调用 `POST /api/v1/organization-invitations/accept`。邀请接受与成员创建在同一事务内完成。

组织管理员角色不自动获得知识库或文档读取权限。内容上下文应在实现具体资源后调用组织授权端口，并对资源组织 ID 与资源 ID 同时加约束；本阶段不提供空的内容授权表或允许所有访问的占位实现。

## 限流与错误

注册/验证和重置邮件按来源 IP 与邮箱摘要限流；登录按来源 IP 和邮箱摘要限流。密码哈希并发上限为每实例四个任务，达到上限时快速返回 `503`。邮箱是否注册、登录失败原因和找回密码结果不会在公开响应中暴露。会话失效返回 `401`，CSRF 或角色不足返回 `403`，资源不存在返回 `404`，操作冲突返回 `409`。
