package application

import "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"

// MaxPasswordBytes exposes the input bound to inbound adapters without exposing domain models.
// MaxPasswordBytes 向入站适配器提供输入上限，不暴露领域模型。
const MaxPasswordBytes = domain.MaxPasswordBytes

// Stable errors allow inbound adapters to map outcomes without importing domain models.
// 稳定错误允许入站适配器映射结果，而无需引用领域模型。
var (
	ErrInvalidCredentials       = domain.ErrInvalidCredentials
	ErrInvalidToken             = domain.ErrInvalidToken
	ErrInvalidEmail             = domain.ErrInvalidEmail
	ErrInvalidUsername          = domain.ErrInvalidUsername
	ErrInvalidPassword          = domain.ErrInvalidPassword
	ErrCommonPassword           = domain.ErrCommonPassword
	ErrInvalidDisplayName       = domain.ErrInvalidDisplayName
	ErrReauthenticationRequired = domain.ErrReauthenticationRequired
	ErrConflict                 = domain.ErrConflict
	ErrAccountLinkRequired      = domain.ErrAccountLinkRequired
	ErrUnavailable              = domain.ErrUnavailable
	ErrGitHubUnavailable        = domain.ErrGitHubUnavailable
	ErrGitHubEmailMissing       = domain.ErrGitHubEmailMissing
	ErrNotFound                 = domain.ErrNotFound
)
