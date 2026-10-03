package integration_test

import (
	"context"
	"os"
	"strings"
	"testing"

	idinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/infrastructure"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	orginfra "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/infrastructure"
	"gorm.io/gorm"
)

const legacyOrg = "00000000-0000-4000-8000-000000000001"
const legacyMember = "00000000-0000-4000-8000-000000000002"
const legacyDepartment = "00000000-0000-4000-8000-000000000003"

func legacyDatabase(t *testing.T) (*gorm.DB, context.Context) {
	t.Helper()
	db, ctx := testDatabaseThrough(t, false)
	f := &fixture{db: db, ctx: ctx, ids: idinfra.NewStore(db, nil)}
	a := f.account(t, "legacy@example.com")
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := tx.Exec("INSERT INTO organizations(id,name,owner_membership_id,created_at,updated_at) VALUES(?,?,?,clock_timestamp(),clock_timestamp())", legacyOrg, "Legacy", legacyMember).Error; e != nil {
			return e
		}
		return tx.Exec("INSERT INTO memberships(id,organization_id,user_id,role,status,created_at,updated_at) VALUES(?,?,?,'owner','active',clock_timestamp(),clock_timestamp())", legacyMember, legacyOrg, a.Snapshot().ID).Error
	})
	if err != nil {
		t.Fatal(err)
	}
	return db, ctx
}
func applyDDD(t *testing.T, db *gorm.DB, ctx context.Context) error {
	t.Helper()
	body, e := os.ReadFile("../../sql/migrations/organizations/005_ddd_boundaries.sql")
	if e != nil {
		t.Fatal(e)
	}
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return tx.Exec(string(body)).Error })
}
func TestMigrationConvertsSingleOwnerAndRemovesCrossContextForeignKeys(t *testing.T) {
	db, ctx := legacyDatabase(t)
	if e := applyDDD(t, db, ctx); e != nil {
		t.Fatal(e)
	}
	store := orginfra.NewStore(db)
	o, e := store.LoadOrganization(ctx, legacyOrg, organization.NoLock)
	if e != nil {
		t.Fatal(e)
	}
	var role string
	if e := db.Table("memberships").Select("role").Where("id=?", legacyMember).Scan(&role).Error; e != nil || role != "admin" || string(o.Snapshot().OwnerMembershipID) != legacyMember {
		t.Fatal("ownership conversion failed", e)
	}
	var topologies int64
	if e := db.Table("organization_topologies").Count(&topologies).Error; e != nil || topologies != 1 {
		t.Fatal("topology protection missing", e)
	}
	var foreignKeys int64
	if e := db.Raw(`SELECT count(*) FROM pg_constraint WHERE connamespace=current_schema()::regnamespace AND conname IN ('memberships_user_id_fkey','audit_events_actor_user_id_fkey','audit_events_organization_id_fkey')`).Scan(&foreignKeys).Error; e != nil || foreignKeys != 0 {
		t.Fatal("cross-context foreign keys retained", e)
	}
}
func TestMigrationRejectsCyclesAndMissingPrimaryAssignments(t *testing.T) {
	for _, corruption := range []string{"cycle", "primary"} {
		t.Run(corruption, func(t *testing.T) {
			db, ctx := legacyDatabase(t)
			if e := db.Exec("INSERT INTO departments(id,organization_id,name,created_at,updated_at) VALUES(?,?,?,clock_timestamp(),clock_timestamp())", legacyDepartment, legacyOrg, "A").Error; e != nil {
				t.Fatal(e)
			}
			if corruption == "cycle" {
				other := "00000000-0000-4000-8000-000000000004"
				if e := db.Exec("INSERT INTO departments(id,organization_id,parent_id,name,created_at,updated_at) VALUES(?,?,?, ?,clock_timestamp(),clock_timestamp())", other, legacyOrg, legacyDepartment, "B").Error; e != nil {
					t.Fatal(e)
				}
				if e := db.Exec("UPDATE departments SET parent_id=? WHERE id=?", other, legacyDepartment).Error; e != nil {
					t.Fatal(e)
				}
			} else {
				if e := db.Exec("INSERT INTO membership_departments(organization_id,membership_id,department_id,is_primary) VALUES(?,?,?,false)", legacyOrg, legacyMember, legacyDepartment).Error; e != nil {
					t.Fatal(e)
				}
			}
			if e := applyDDD(t, db, ctx); e == nil || !strings.Contains(e.Error(), "invalid department hierarchy or primary assignment") {
				t.Fatal("corrupt legacy departments accepted", e)
			}
			var role string
			if e := db.Table("memberships").Select("role").Where("id=?", legacyMember).Scan(&role).Error; e != nil || role != "owner" {
				t.Fatal("failed migration changed old role", e)
			}
		})
	}
}
