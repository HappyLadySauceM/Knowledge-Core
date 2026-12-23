package assembly_test

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"

	"path/filepath"

	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/database"

	migrations "github.com/HappyLadySauceM/Knowledge-Core/sql/sqlite"
	"gorm.io/gorm"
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
	db, pool, err := database.Open(context.Background(), config.DatabaseConfig{Driver: "sqlite", Path: path})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := pool.Close(); err != nil {
			t.Error(err)
		}
	})
	return db
}

func organizationOwner(t *testing.T, f *fixture) (string, string) {
	t.Helper()
	account := f.account(t, "owner@example.com")
	actor := string(account.Snapshot().ID)
	org, err := initSite(f.ctx, f, actor)
	if err != nil {
		t.Fatal(err)
	}
	return org.ID, actor
}

func initSite(ctx context.Context, f *fixture, actor string) (org contracts.InitialOrganization, err error) {
	err = assembly.NewOrganizationWork(f.db, nil).Within(ctx, func(tx organization.Transaction) error {
		org, err = organization.InitializeOrganization(ctx, contracts.InitializationCommand{UserID: actor, Name: "Blog"}, tx)
		return err
	})
	return
}
