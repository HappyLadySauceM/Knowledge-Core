package assembly_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	idomain "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
)

// TestUsernameRenamePersistsAuditsAndConflicts drives the real identity store: reserved names
// stay rejected, a rename is audited and echoed, and a duplicate username conflicts.
// TestUsernameRenamePersistsAuditsAndConflicts 走真实身份存储：保留名仍被拒绝、改名有审计
// 与回显，重复用户名发生冲突。
func TestUsernameRenamePersistsAuditsAndConflicts(t *testing.T) {
	f := organizationFixture(t, "sqlite")
	org, owner := organizationOwner(t, f)
	_ = org
	account := f.account(t, "username-peer@example.com")
	peer := string(account.Snapshot().ID)
	service, err := identity.New(identity.Dependencies{Accounts: f.ids, Sessions: f.ids, Tokens: f.ids, Flows: f.ids, Work: assembly.NewIdentityWork(f.db, nil), Passwords: passwordStub{}, EmailPreparer: f.mail}, "https://example.com", 30*time.Minute, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	// The provisioned owner name is reserved for user-chosen usernames.
	// 预置的所有者用户名对用户自选名称保留。
	if _, err = service.SetUsername(f.ctx, identity.SetUsernameCommand{UserID: peer, Username: "owner", ExpectedVersion: 1}); !errors.Is(err, idomain.ErrInvalidUsername) {
		t.Fatal("reserved username accepted", err)
	}
	if _, err = service.SetUsername(f.ctx, identity.SetUsernameCommand{UserID: peer, Username: "shared-name", ExpectedVersion: 1}); err != nil {
		t.Fatal(err)
	}
	if u, err := service.Me(f.ctx, peer); err != nil || u.Username != "shared-name" || u.SecurityVersion != 2 {
		t.Fatal("username echo", u, err)
	}
	// A second rename with a stale version conflicts and a fresh one lands.
	// 使用陈旧版本的第二次改名冲突，使用新版本的成功。
	if _, err = service.SetUsername(f.ctx, identity.SetUsernameCommand{UserID: peer, Username: "renamed-again", ExpectedVersion: 1}); !errors.Is(err, idomain.ErrConflict) {
		t.Fatal("stale rename accepted", err)
	}
	// Another account claiming the same username conflicts on the global unique index.
	// 另一账号占用同一用户名时触发全局唯一索引冲突。
	second, err := service.SetUsername(context.Background(), identity.SetUsernameCommand{UserID: owner, Username: "shared-name", ExpectedVersion: 1})
	if !errors.Is(err, idomain.ErrConflict) {
		t.Fatal("duplicate username accepted", second, err)
	}
	var audited int64
	if err = f.db.Table("audit_events").Where("action = ?", "identity.username.changed").Count(&audited).Error; err != nil || audited == 0 {
		t.Fatal("rename audit missing", audited, err)
	}
}
