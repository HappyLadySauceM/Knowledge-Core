// Package domain contains organization membership and department invariants.
// Package domain 保存组织成员与部门领域规则。
package domain

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrForbidden                = errors.New("organization permission denied")
	ErrNotFound                 = errors.New("organization resource not found")
	ErrConflict                 = errors.New("organization operation conflicts with current state")
	ErrInvalid                  = errors.New("invalid organization input")
	ErrReauthenticationRequired = errors.New("recent authentication is required")
)

const (
	RoleOwner  = "owner"
	RoleAdmin  = "admin"
	RoleMember = "member"
)

// ValidateRole accepts the three fixed first-release organization roles.
// ValidateRole 校验首期固定的三种组织角色。
func ValidateRole(role string, allowOwner bool) error {
	if role == RoleAdmin || role == RoleMember || (allowOwner && role == RoleOwner) {
		return nil
	}
	return ErrInvalid
}

// ValidateDepartment checks normalized department names and request boundaries.
// ValidateDepartment 校验部门名称及请求边界。
func ValidateDepartment(name string) error {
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

// CanManageMember protects owner and administrator assignments from peer mutation.
// CanManageMember 阻止同级权限修改 owner 和管理员。
func CanManageMember(actorRole, targetRole, nextRole string) error {
	if actorRole == RoleOwner {
		return ValidateRole(nextRole, false)
	}
	if actorRole != RoleAdmin {
		return ErrForbidden
	}
	if targetRole != RoleMember || nextRole != RoleMember {
		return ErrForbidden
	}
	return nil
}
