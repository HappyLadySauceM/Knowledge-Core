package assembly_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	migrations "github.com/HappyLadySauceM/Knowledge-Core/sql/sqlite"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func organizationFixture(t *testing.T, backend string) *fixture {
	t.Helper()
	if backend == "postgres" {
		return newFixture(t)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	t.Cleanup(cancel)
	db := openOrganizationSQLite(t, filepath.Join(t.TempDir(), "organization.db"))
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations.Apply(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return newFixtureWithDatabase(t, db, ctx)
}

func openOrganizationSQLite(t *testing.T, path string) *gorm.DB {
	t.Helper()
	dsn := filepath.ToSlash(path) + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{TranslateError: true, Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	pool.SetMaxIdleConns(1)
	t.Cleanup(func() {
		if err := pool.Close(); err != nil {
			t.Error(err)
		}
	})
	return db
}

// organizationPeer uses a separate SQLite pool so races exercise database locks, not one connection's queue.
// organizationPeer 使用独立 SQLite 连接池，让竞争验证数据库锁而非单连接队列。
func organizationPeer(t *testing.T, f *fixture) *organization.Service {
	t.Helper()
	if f.db.Dialector.Name() != "sqlite" {
		return f.organization
	}
	var sequence int
	var name, path string
	if err := f.db.Raw("PRAGMA database_list").Row().Scan(&sequence, &name, &path); err != nil {
		t.Fatal(err)
	}
	return newFixtureWithDatabase(t, openOrganizationSQLite(t, path), f.ctx).organization
}

func organizationOwner(t *testing.T, f *fixture) (string, string) {
	t.Helper()
	account := f.account(t, "owner@example.com")
	actor := string(account.Snapshot().ID)
	org, err := f.organization.Create(f.ctx, organization.CreateCommand{UserID: actor, Name: "Test organization"})
	if err != nil {
		t.Fatal(err)
	}
	return org.ID, actor
}

func createDepartment(t *testing.T, f *fixture, org, actor, name, parent string) string {
	t.Helper()
	if err := f.organization.CreateDepartment(f.ctx, organization.DepartmentCommand{ActorID: actor, OrganizationID: org, Name: name, ParentID: parent}); err != nil {
		t.Fatal(err)
	}
	rows, err := f.organization.Departments(f.ctx, organization.OrganizationQuery{UserID: actor, OrganizationID: org})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.Name == name {
			return row.ID
		}
	}
	t.Fatalf("created department %q is missing", name)
	return ""
}

func auditCount(t *testing.T, f *fixture, org string) int64 {
	t.Helper()
	var count int64
	if err := f.db.WithContext(f.ctx).Table("audit_events").Where("organization_id=?", org).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	return count
}

func TestOrganizationHierarchyWorkflow(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, actor := organizationOwner(t, f)
			root := createDepartment(t, f, org, actor, "Root", "")
			child := createDepartment(t, f, org, actor, "Child", root)
			grandchild := createDepartment(t, f, org, actor, "Grandchild", child)
			other := createDepartment(t, f, org, actor, "Other", "")
			chain, err := f.orgs.Ancestors(f.ctx, org, grandchild)
			if err != nil || len(chain) != 3 || string(chain[0].ID) != grandchild || string(chain[1].ID) != child || string(chain[2].ID) != root {
				t.Fatal("ancestor order is not nearest-first", chain, err)
			}
			if empty, err := f.orgs.Ancestors(f.ctx, org, ""); err != nil || len(empty) != 0 {
				t.Fatal("root unexpectedly has ancestors", empty, err)
			}
			for _, parent := range []string{root, grandchild, "11111111-1111-4111-8111-111111111111"} {
				before, err := f.orgs.LoadDepartment(f.ctx, org, root)
				if err != nil {
					t.Fatal(err)
				}
				count := auditCount(t, f, org)
				err = f.organization.UpdateDepartment(f.ctx, organization.DepartmentCommand{ActorID: actor, OrganizationID: org, DepartmentID: root, ParentID: parent, Name: "Must not commit"})
				if !errors.Is(err, organization.ErrInvalid) {
					t.Fatal("invalid hierarchy accepted", parent, err)
				}
				after, err := f.orgs.LoadDepartment(f.ctx, org, root)
				if err != nil || !reflect.DeepEqual(before.Snapshot(), after.Snapshot()) || auditCount(t, f, org) != count {
					t.Fatal("rejected move changed state or audit", err)
				}
			}
			command := organization.DepartmentCommand{ActorID: actor, OrganizationID: org, DepartmentID: child, ParentID: other, Name: "Moved"}
			before, err := f.orgs.LoadDepartment(f.ctx, org, child)
			if err != nil {
				t.Fatal(err)
			}
			count := auditCount(t, f, org)
			if err := f.brokenOrganization(t).UpdateDepartment(f.ctx, command); !errors.Is(err, organization.ErrUnavailable) {
				t.Fatal("injected audit failure did not abort move", err)
			}
			after, err := f.orgs.LoadDepartment(f.ctx, org, child)
			if err != nil || !reflect.DeepEqual(before.Snapshot(), after.Snapshot()) || auditCount(t, f, org) != count {
				t.Fatal("failed audit retained department changes", err)
			}
			if err := f.organization.UpdateDepartment(f.ctx, command); err != nil {
				t.Fatal(err)
			}
			chain, err = f.orgs.Ancestors(f.ctx, org, grandchild)
			if err != nil || len(chain) != 3 || string(chain[1].ID) != child || string(chain[2].ID) != other {
				t.Fatal("successful move did not update ancestor chain", chain, err)
			}
			departmentsBefore, err := f.organization.Departments(f.ctx, organization.OrganizationQuery{UserID: actor, OrganizationID: org})
			if err != nil {
				t.Fatal(err)
			}
			count = auditCount(t, f, org)
			if err := f.brokenOrganization(t).CreateDepartment(f.ctx, organization.DepartmentCommand{ActorID: actor, OrganizationID: org, Name: "Rolled back child", ParentID: other}); !errors.Is(err, organization.ErrUnavailable) {
				t.Fatal("injected audit failure did not abort creation", err)
			}
			departmentsAfter, err := f.organization.Departments(f.ctx, organization.OrganizationQuery{UserID: actor, OrganizationID: org})
			if err != nil || !reflect.DeepEqual(departmentsBefore, departmentsAfter) || auditCount(t, f, org) != count {
				t.Fatal("failed audit retained a new department", err)
			}
			memberBefore, err := f.orgs.MemberByUser(f.ctx, org, actor, organization.NoLock)
			if err != nil {
				t.Fatal(err)
			}
			assign := organization.AssignDepartmentsCommand{ActorID: actor, OrganizationID: org, MembershipID: string(memberBefore.Snapshot().ID), DepartmentIDs: []string{other}, PrimaryDepartmentID: other}
			if err := f.brokenOrganization(t).SetMemberDepartments(f.ctx, assign); !errors.Is(err, organization.ErrUnavailable) {
				t.Fatal("injected audit failure did not abort assignment", err)
			}
			memberAfter, err := f.orgs.MemberByUser(f.ctx, org, actor, organization.NoLock)
			if err != nil || !reflect.DeepEqual(memberBefore.Snapshot(), memberAfter.Snapshot()) || auditCount(t, f, org) != count {
				t.Fatal("failed audit retained membership or assignment changes", err)
			}
			canceled, cancel := context.WithCancel(f.ctx)
			cancel()
			if _, err := f.orgs.Ancestors(canceled, org, child); !errors.Is(err, context.Canceled) {
				t.Fatal("ancestor query ignored cancellation", err)
			}
			if _, err := f.organization.Create(f.ctx, organization.CreateCommand{UserID: actor, Name: "Second"}); !errors.Is(err, organization.ErrConflict) {
				t.Fatal("deployment accepted a second organization", err)
			}
		})
	}
}

type hierarchyRow struct {
	ID, OrganizationID   string
	ParentID             *string
	Name                 string
	SortOrder            int
	Version              int64
	CreatedAt, UpdatedAt time.Time
}

func (hierarchyRow) TableName() string { return "departments" }

func TestAncestorLimitAndCorruptCycle(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, actor := organizationOwner(t, f)
			rows := make([]hierarchyRow, 1025)
			now := time.Now().UTC()
			for i := range rows {
				id, err := cryptoutil.NewID()
				if err != nil {
					t.Fatal(err)
				}
				rows[i] = hierarchyRow{ID: id, OrganizationID: org, Name: fmt.Sprintf("Level %d", i), Version: 1, CreatedAt: now, UpdatedAt: now}
				if i > 0 {
					parent := rows[i-1].ID
					rows[i].ParentID = &parent
				}
			}
			if err := f.db.WithContext(f.ctx).CreateInBatches(rows, 100).Error; err != nil {
				t.Fatal(err)
			}
			chain, err := f.orgs.Ancestors(f.ctx, org, rows[1023].ID)
			if err != nil || len(chain) != 1024 || string(chain[0].ID) != rows[1023].ID || string(chain[1023].ID) != rows[0].ID {
				t.Fatal("valid ancestor boundary failed", len(chain), err)
			}
			if _, err := f.orgs.Ancestors(f.ctx, org, rows[1024].ID); !errors.Is(err, organization.ErrInvalid) {
				t.Fatal("oversized ancestry was truncated or accepted", err)
			}
			before := auditCount(t, f, org)
			if err := f.organization.CreateDepartment(f.ctx, organization.DepartmentCommand{ActorID: actor, OrganizationID: org, Name: "Over limit", ParentID: rows[1024].ID}); !errors.Is(err, organization.ErrInvalid) {
				t.Fatal("oversized ancestry allowed creation", err)
			}
			var departmentCount int64
			if err := f.db.WithContext(f.ctx).Model(&hierarchyRow{}).Where("organization_id=?", org).Count(&departmentCount).Error; err != nil || departmentCount != 1025 || auditCount(t, f, org) != before {
				t.Fatal("oversized ancestry rejection left partial state", departmentCount, err)
			}
			// Create a two-node corrupt cycle through fixtures, without weakening database constraints.
			// 通过测试数据构造双节点损坏环，不放宽数据库约束。
			a, b := rows[0], rows[1]
			if err := f.db.WithContext(f.ctx).Model(&hierarchyRow{}).Where("id=?", a.ID).Update("parent_id", b.ID).Error; err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(f.ctx, 2*time.Second)
			defer cancel()
			chain, err = f.orgs.Ancestors(ctx, org, b.ID)
			if err != nil || len(chain) != 2 {
				t.Fatal("cycle traversal failed to terminate", chain, err)
			}
			candidate := domain.DepartmentState{ID: domain.DepartmentID(rows[2].ID), OrganizationID: domain.OrganizationID(org), ParentID: domain.DepartmentID(b.ID)}
			if err := domain.DepartmentHierarchyPolicy(candidate, chain); !errors.Is(err, domain.ErrInvalid) {
				t.Fatal("corrupt cycle interpreted as a complete valid chain", err)
			}
		})
	}
}

func TestDepartmentForeignParentRejected(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, actor := organizationOwner(t, f)
			foreignID, err := cryptoutil.NewID()
			if err != nil {
				t.Fatal(err)
			}
			memberID, err := cryptoutil.NewID()
			if err != nil {
				t.Fatal(err)
			}
			foreign, err := domain.NewOrganization(domain.OrganizationID(foreignID), "Foreign fixture", domain.MembershipID(memberID), actor)
			if err != nil {
				t.Fatal(err)
			}
			member, err := domain.NewMembership(domain.MembershipID(memberID), domain.OrganizationID(foreignID), actor, domain.RoleAdmin)
			if err != nil {
				t.Fatal(err)
			}
			// Foreign rows are a security fixture, not a second organization created through the product API.
			// 外部组织行用于安全测试，并非通过产品接口创建第二个组织。
			if err := assembly.NewOrganizationWork(f.db, nil).Within(f.ctx, func(tx organization.Transaction) error {
				if err := tx.Organizations.InsertOrganization(f.ctx, foreign); err != nil {
					return err
				}
				return tx.Memberships.InsertMembership(f.ctx, member)
			}); err != nil {
				t.Fatal(err)
			}
			parent := createDepartment(t, f, foreignID, actor, "Foreign root", "")
			before := auditCount(t, f, org)
			if err := f.organization.CreateDepartment(f.ctx, organization.DepartmentCommand{ActorID: actor, OrganizationID: org, Name: "Must not exist", ParentID: parent}); !errors.Is(err, organization.ErrInvalid) {
				t.Fatal("foreign parent accepted", err)
			}
			departments, err := f.organization.Departments(f.ctx, organization.OrganizationQuery{UserID: actor, OrganizationID: org})
			if err != nil || len(departments) != 0 || auditCount(t, f, org) != before {
				t.Fatal("foreign-parent rejection left partial state", departments, err)
			}
		})
	}
}

// TestOrganizationReadSnapshotConsistency verifies WAL and repeatable-read snapshots across a committed peer write.
// TestOrganizationReadSnapshotConsistency 验证 WAL 与可重复读快照在独立写事务提交后仍保持一致。
func TestOrganizationReadSnapshotConsistency(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, actor := organizationOwner(t, f)
			target := createDepartment(t, f, org, actor, "Before", "")
			parent := createDepartment(t, f, org, actor, "Parent", "")
			peer := organizationPeer(t, f)
			if err := assembly.NewOrganizationWork(f.db, nil).Read(f.ctx, func(tx organization.Transaction) error {
				before, err := tx.Departments.LoadDepartment(f.ctx, org, target)
				if err != nil {
					return err
				}
				if err := peer.UpdateDepartment(f.ctx, organization.DepartmentCommand{ActorID: actor, OrganizationID: org, DepartmentID: target, Name: "After", ParentID: parent}); err != nil {
					return err
				}
				after, err := tx.Departments.LoadDepartment(f.ctx, org, target)
				if err != nil {
					return err
				}
				if !reflect.DeepEqual(before.Snapshot(), after.Snapshot()) {
					t.Fatal("read transaction changed its snapshot after peer commit")
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			fresh, err := f.orgs.LoadDepartment(f.ctx, org, target)
			if err != nil || fresh.Snapshot().Name != "After" || string(fresh.Snapshot().ParentID) != parent {
				t.Fatal("fresh read did not observe committed peer write", err)
			}
		})
	}
}
