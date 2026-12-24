// Package v1 contains versioned request and response contracts for identity APIs.
// Package v1 保存身份认证接口的版本化请求与响应契约。
package v1

type EmailRequest struct {
	Email string `json:"email" binding:"required,max=254"`
}
type ConfirmRegistrationRequest struct {
	Token       string `json:"token" binding:"required,max=128"`
	Password    string `json:"password" binding:"required"`
	DisplayName string `json:"display_name" binding:"required,max=160"`
}
type LoginRequest struct {
	// Identifier accepts either the normalized email address or the account username.
	// Identifier 接受规范化邮箱地址或账号用户名。
	Identifier string `json:"identifier" binding:"required,max=254"`
	Password   string `json:"password" binding:"required"`
}
type PasswordResetRequest struct {
	Token       string `json:"token" binding:"required,max=128"`
	NewPassword string `json:"new_password" binding:"required"`
}
type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" binding:"required"`
	NewPassword     string `json:"new_password" binding:"required"`
}
type SetUsernameRequest struct {
	Username string `json:"username" binding:"required,max=64"`
	// ExpectedVersion is the SecurityVersion observed by the client for optimistic concurrency.
	// ExpectedVersion 是客户端观察到的 SecurityVersion，用于乐观并发控制。
	ExpectedVersion int64 `json:"expected_version" binding:"required,min=1"`
}
type ReauthenticateRequest struct {
	Password string `json:"password" binding:"required"`
}
type GitHubStartRequest struct {
	Intent string `json:"intent" binding:"required,oneof=login link reauthenticate"`
}
type CSRFResponse struct {
	Token string `json:"token"`
}
type UserResponse struct {
	IsOwner            bool   `json:"is_owner"`
	SecurityVersion    int64  `json:"security_version"`
	ID                 string `json:"id"`
	Username           string `json:"username"`
	Email              string `json:"email"`
	DisplayName        string `json:"display_name"`
	MustChangePassword bool   `json:"must_change_password"`
}
type SessionResponse struct {
	IP         string `json:"ip"`
	Device     string `json:"device"`
	Current    bool   `json:"current"`
	ID         string `json:"id"`
	AuthTime   int64  `json:"auth_time"`
	LastSeenAt int64  `json:"last_seen_at"`
	ExpiresAt  int64  `json:"expires_at"`
}
type GitHubStartResponse struct {
	AuthorizationURL string `json:"authorization_url"`
}
type MessageResponse struct {
	Status string `json:"status"`
}

type ReaderRegistrationRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}
type ProfileRequest struct {
	DisplayName string `json:"display_name"`
}

type EmailConfirmation struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}
