package application

import "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"

// Stable errors keep HTTP adapters independent of aggregate packages.
// 稳定错误使 HTTP 适配器独立于聚合包。
var (
	ErrInvalid                  = domain.ErrInvalid
	ErrForbidden                = domain.ErrForbidden
	ErrReauthenticationRequired = domain.ErrReauthenticationRequired
	ErrConflict                 = domain.ErrConflict
	ErrNotFound                 = domain.ErrNotFound
	ErrUnavailable              = domain.ErrUnavailable
)
