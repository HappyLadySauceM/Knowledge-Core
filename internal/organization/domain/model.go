// Package domain contains site ownership and membership invariants.
// Package domain 保存站主与成员领域规则。
package domain

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrForbidden = errors.New("organization permission denied")
	ErrNotFound  = errors.New("organization resource not found")
	ErrConflict  = errors.New("organization operation conflicts with current state")
	ErrInvalid   = errors.New("invalid organization input")
)

const (
	RoleOwner  = "owner"
	RoleAdmin  = "admin"
	RoleMember = "member"
)

// ValidateSiteName checks normalized site names and request boundaries.
// ValidateSiteName 校验站点名称及请求边界。
func ValidateSiteName(name string) error {
	name = strings.TrimSpace(name)
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) < 1 || utf8.RuneCountInString(name) > 160 {
		return ErrInvalid
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return ErrInvalid
		}
	}
	return nil
}
