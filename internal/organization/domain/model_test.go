package domain

import (
	"errors"
	"testing"
)

// TestOwnerRoleChangesRequireExplicitOwnershipTransfer protects the single-owner invariant.
// TestOwnerRoleChangesRequireExplicitOwnershipTransfer 确保 owner 变更必须通过明确的转移用例完成。
func TestOwnerRoleChangesRequireExplicitOwnershipTransfer(t *testing.T) {
	if err := CanManageMember(RoleOwner, RoleMember, RoleAdmin); err != nil {
		t.Fatalf("owner could not promote a member to admin: %v", err)
	}
	if err := CanManageMember(RoleOwner, RoleMember, RoleOwner); !errors.Is(err, ErrInvalid) {
		t.Fatalf("ordinary role update assigned a second owner: %v", err)
	}
	if err := CanManageMember(RoleAdmin, RoleAdmin, RoleMember); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin changed another admin: %v", err)
	}
}

// TestDepartmentNamesUseCharacterLimits keeps Unicode names consistent with PostgreSQL length checks.
// TestDepartmentNamesUseCharacterLimits 确保 Unicode 名称长度规则与 PostgreSQL 一致。
func TestDepartmentNamesUseCharacterLimits(t *testing.T) {
	name := "知识部门知识部门知识部门知识部门知识部门知识部门知识部门知识部门知识部门知识部门知识部门知识部门知识部门知识部门知识部门知识部门"
	if err := ValidateDepartment(name); err != nil {
		t.Fatalf("valid 64-character department name rejected: %v", err)
	}
	if err := ValidateDepartment(" "); err == nil {
		t.Fatal("blank department name accepted")
	}
	if err := ValidateDepartment("North\nDivision"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("control character department name error = %v, want invalid", err)
	}
}
