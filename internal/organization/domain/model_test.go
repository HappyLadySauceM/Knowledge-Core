package domain

import (
	"errors"
	"testing"
)

// TestOwnerRoleChangesRequireExplicitOwnershipTransfer protects the single-owner invariant.
// TestOwnerRoleChangesRequireExplicitOwnershipTransfer 确保 owner 变更必须通过明确的转移用例完成。
func TestOwnerRoleChangesRequireExplicitOwnershipTransfer(t *testing.T) {
	o, owner, admin, member := organizationFixture(t)
	if e := member.Update(o, owner, RoleAdmin, Active); e != nil {
		t.Fatal(e)
	}
	if e := member.Update(o, owner, RoleOwner, Active); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	if e := admin.Update(o, admin, RoleMember, Active); !errors.Is(e, ErrForbidden) {
		t.Fatal(e)
	}
	if e := owner.Update(o, owner, RoleMember, Suspended); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	if e := owner.Remove(o, owner); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	if e := o.TransferOwnership(owner, &member); e != nil {
		t.Fatal(e)
	}
	if o.EffectiveRole(owner) != RoleAdmin || o.EffectiveRole(member) != RoleOwner {
		t.Fatal("ownership was duplicated")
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
