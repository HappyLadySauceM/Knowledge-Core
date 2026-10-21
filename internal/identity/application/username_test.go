package application

import (
	"context"
	"errors"
	"testing"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
)

// TestSetUsernameChangesIdentifierWithCASAndAudit proves a user-chosen username becomes the
// sign-in identifier, advances the security version, and leaves exactly one audit record.
// TestSetUsernameChangesIdentifierWithCASAndAudit 证明用户自选用户名成为登录标识、
// 递增安全版本，并留下恰好一条审计记录。
func TestSetUsernameChangesIdentifierWithCASAndAudit(t *testing.T) {
	s, r, id := authFixture(t)
	v, err := s.SetUsername(context.Background(), SetUsernameCommand{UserID: id, Username: "alice.doe", ExpectedVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	if v.Username != "alice.doe" || v.SecurityVersion != 2 {
		t.Fatal("username change result", v)
	}
	if len(r.auditRecords) != 1 || r.auditRecords[0].Action != "identity.username.changed" || r.auditRecords[0].ActorID != id {
		t.Fatal("audit trail", r.auditRecords)
	}
	if _, err = s.Login(context.Background(), LoginCommand{Identifier: "alice.doe", Password: "correct password"}); err != nil {
		t.Fatal("new username cannot sign in", err)
	}
}

// TestSetUsernameRejectsReservedNamesFormatsAndStaleVersions keeps reserved platform identities,
// malformed names and stale CAS versions out without recording any audit trail.
// TestSetUsernameRejectsReservedNamesFormatsAndStaleVersions 拒绝保留平台身份、格式错误的
// 名称与陈旧 CAS 版本，且不产生任何审计记录。
func TestSetUsernameRejectsReservedNamesFormatsAndStaleVersions(t *testing.T) {
	s, r, id := authFixture(t)
	invalid := []SetUsernameCommand{
		{UserID: id, Username: "admin", ExpectedVersion: 1},
		{UserID: id, Username: "KnowledgeCore", ExpectedVersion: 1},
		{UserID: id, Username: "ab", ExpectedVersion: 1},
		{UserID: id, Username: "-bad", ExpectedVersion: 1},
		{UserID: id, Username: "has space", ExpectedVersion: 1},
	}
	for _, in := range invalid {
		if _, err := s.SetUsername(context.Background(), in); !errors.Is(err, domain.ErrInvalidUsername) {
			t.Fatal("invalid username accepted", in.Username, err)
		}
	}
	if _, err := s.SetUsername(context.Background(), SetUsernameCommand{UserID: id, Username: "stale-retry", ExpectedVersion: 99}); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("stale version accepted", err)
	}
	if len(r.auditRecords) != 0 {
		t.Fatal("rejected attempts were audited", r.auditRecords)
	}
	if _, err := s.SetUsername(context.Background(), SetUsernameCommand{UserID: id, Username: "alice.doe", ExpectedVersion: 1}); err != nil {
		t.Fatal(err)
	}
}

// TestSetUsernameRejectsEmailShapedNames keeps at-sign identifiers out of usernames, so a
// username can never collide with the email lookup path.
// TestSetUsernameRejectsEmailShapedNames 拒绝含 at 符号的用户名，
// 使用户名永远不会与邮箱查找路径冲突。
func TestSetUsernameRejectsEmailShapedNames(t *testing.T) {
	s, _, id := authFixture(t)
	if _, err := s.SetUsername(context.Background(), SetUsernameCommand{UserID: id, Username: "alice@example.com", ExpectedVersion: 1}); !errors.Is(err, domain.ErrInvalidUsername) {
		t.Fatal("email-shaped username accepted", err)
	}
}
