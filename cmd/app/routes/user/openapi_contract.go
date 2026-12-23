package user

import (
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
)

var _ common.BaseResponse

// This file declares Swagger operation contracts for routes registered by Register.
// 本文件声明由 Register 注册的路由对应的 Swagger 契约。

// @Summary Get a CSRF token
// @Summary 获取 CSRF 令牌
// @Tags identity
// @Produce json
// @Success 200 {object} common.BaseResponse
// @Failure 408 {object} common.BaseResponse "Request was canceled"
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/auth/csrf [get]
func csrfContract() {}

// @Summary Sign in with email and password
// @Summary 使用邮箱和密码登录
// @Tags identity
// @Accept json
// @Produce json
// @Param request body v1.LoginRequest true "Verified account credentials"
// @Param X-CSRF-Token header string true "Token returned by GET /auth/csrf"
// @Success 200 {object} common.BaseResponse
// @Failure 413 {object} common.BaseResponse "Request body exceeds the allowed limit"
// @Failure 408 {object} common.BaseResponse "Request was canceled"
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/auth/login [post]
func loginContract(_ v1.LoginRequest) {}

// @Summary Sign out the current session
// @Summary 退出当前会话
// @Tags identity
// @Produce json
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 408 {object} common.BaseResponse "Request was canceled"
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/auth/logout [post]
func logoutContract() {}

// @Summary Sign out all sessions
// @Summary 退出所有会话
// @Tags identity
// @Produce json
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 408 {object} common.BaseResponse "Request was canceled"
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/auth/logout-all [post]
func logoutAllContract() {}

// @Summary Request a password reset email
// @Summary 申请密码重置邮件
// @Tags identity
// @Accept json
// @Produce json
// @Param request body v1.EmailRequest true "Account email address"
// @Param X-CSRF-Token header string true "Token returned by GET /auth/csrf"
// @Success 202 {object} common.BaseResponse
// @Failure 413 {object} common.BaseResponse "Request body exceeds the allowed limit"
// @Failure 408 {object} common.BaseResponse "Request was canceled"
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/auth/password/forgot [post]
func forgotPasswordContract(_ v1.EmailRequest) {}

// @Summary Set a new password using a one-time reset token
// @Summary 使用一次性重置令牌设置新密码
// @Tags identity
// @Accept json
// @Produce json
// @Param request body v1.PasswordResetRequest true "Reset token and new password"
// @Param X-CSRF-Token header string true "Token returned by GET /auth/csrf"
// @Success 200 {object} common.BaseResponse
// @Failure 413 {object} common.BaseResponse "Request body exceeds the allowed limit"
// @Failure 408 {object} common.BaseResponse "Request was canceled"
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/auth/password/reset [post]
func resetPasswordContract(_ v1.PasswordResetRequest) {}

// @Summary Change the signed-in user's password
// @Summary 修改当前用户密码
// @Tags identity
// @Accept json
// @Produce json
// @Param request body v1.ChangePasswordRequest true "Current and new password"
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 413 {object} common.BaseResponse "Request body exceeds the allowed limit"
// @Failure 408 {object} common.BaseResponse "Request was canceled"
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/users/me/password [post]
func changePasswordContract(_ v1.ChangePasswordRequest) {}

// @Summary Get the signed-in user
// @Summary 获取当前用户
// @Tags identity
// @Produce json
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 408 {object} common.BaseResponse "Request was canceled"
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/users/me [get]
func currentUserContract() {}

// @Summary List active browser sessions
// @Summary 列出有效浏览器会话
// @Tags identity
// @Produce json
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 408 {object} common.BaseResponse "Request was canceled"
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/users/me/sessions [get]
func listSessionsContract() {}

// @Summary Revoke one browser session
// @Summary 撤销一个浏览器会话
// @Tags identity
// @Produce json
// @Param id path string true "Session ID"
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 408 {object} common.BaseResponse "Request was canceled"
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/users/me/sessions/{id} [delete]
func revokeSessionContract() {}

// @Summary Reauthenticate and rotate the current session
// @Summary 重新认证并轮换当前会话
// @Tags identity
// @Accept json
// @Produce json
// @Param request body v1.ReauthenticateRequest true "Current password"
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 413 {object} common.BaseResponse "Request body exceeds the allowed limit"
// @Failure 408 {object} common.BaseResponse "Request was canceled"
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/auth/reauthenticate [post]
func reauthenticateContract(_ v1.ReauthenticateRequest) {}

// @Summary 更新站主用户名
// @Tags identity
// @Security SessionCookie
// @Param body body v1.SetUsernameRequest true "用户名和版本"
// @Success 200 {object} common.BaseResponse{data=v1.UserResponse}
// @Router /api/v1/users/me/username [post]
func setUsernameContract(_ v1.SetUsernameRequest) {}

// @Summary 注册普通读者
// @Tags identity
// @Accept json
// @Produce json
// @Param body body v1.ReaderRegistrationRequest true "注册信息"
// @Success 201 {object} common.BaseResponse
// @Router /api/v1/auth/register [post]
func registerReaderContract() {}

// @Summary 修改个人昵称
// @Tags identity
// @Accept json
// @Produce json
// @Param body body v1.ProfileRequest true "昵称"
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/users/me [patch]
func profileContract() {}

var _ identity.ProfileUpdate

// @Summary 查询注册读者
// @Tags identity
// @Param q query string false "关键词"
// @Param status query string false "active 或 disabled"
// @Param sort query string false "oldest 或 newest"
// @Param offset query int false "偏移量"
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/admin/users [get]
func profileOperation0() {}

// @Summary 查看读者
// @Tags identity
// @Param id path string true "用户标识"
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/admin/users/{id} [get]
func profileOperation1() {}

// @Summary 编辑读者
// @Tags identity
// @Param body body identity.ReaderEdit true "请求参数"
// @Param id path string true "用户标识"
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/admin/users/{id} [patch]
func profileOperation2() {}

// @Summary 查看本人资料
// @Tags identity
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/users/me/profile [get]
func profileOperation3() {}

// @Summary 设置资料与可见性
// @Tags identity
// @Param body body identity.ProfileUpdate true "请求参数"
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/users/me/profile [put]
func profileOperation4() {}

// @Summary 更新头像
// @Tags identity
// @Param body body avatarRequest true "请求参数"
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/users/me/avatar [post]
func profileOperation5() {}

// @Summary 查看个人主页
// @Param view query string false "public 仅返回公开资料"
// @Tags identity
// @Param name path string true "用户标识"
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/blog/users/{name} [get]
func profileOperation6() {}

// @Summary 查看头像
// @Tags identity
// @Param name path string true "用户标识"
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/blog/users/{name}/avatar [get]
func profileOperation7() {}

// @Summary 禁用账号
// @Tags identity
// @Param id path string true "用户标识"
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/admin/users/{id}/disable [post]
func profileOperation8() {}

// @Summary 启用账号
// @Tags identity
// @Param id path string true "用户标识"
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/admin/users/{id}/enable [post]
func profileOperation9() {}

// @Summary 注销读者会话
// @Tags identity
// @Param id path string true "用户标识"
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/admin/users/{id}/logout-all [post]
func profileOperation10() {}

// @Summary 生成重置链接
// @Tags identity
// @Param id path string true "用户标识"
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/admin/users/{id}/reset-password [post]
func profileOperation11() {}
