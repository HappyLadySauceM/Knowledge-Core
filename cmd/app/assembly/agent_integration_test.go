package assembly_test

import (
	"encoding/base64"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	ai "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	infra "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/infrastructure"
	id "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	idinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/infrastructure"
)

func TestAgentAccessAndLimits(t *testing.T) {
	for _, db := range []string{"sqlite", "postgres"} {
		t.Run(db, func(t *testing.T) {
			f := organizationFixture(t, db)
			_, actor := organizationOwner(t, f)
			ctx := f.ctx
			access := id.MCPAccess{Auth: f.identity, Store: idinfra.MCPStore{DB: f.db}}
			g := id.Grant{Name: "local", Scopes: []string{"read"}, Expires: time.Now().Unix() + 3600}
			token, e := access.Issue(ctx, actor, "", g)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = access.Verify(ctx, token); e == nil {
				t.Fatal("disabled service accepted token")
			}
			if e = access.Store.Switch(ctx, true); e != nil {
				t.Fatal(e)
			}
			grant, e := access.Verify(ctx, token)
			if e != nil || grant.Allows("delete") {
				t.Fatal(e)
			}
			if _, err := f.identity.SetUsername(ctx, id.SetUsernameCommand{UserID: actor, Username: "renamed-owner", ExpectedVersion: grant.SecurityVersion}); err != nil {
				t.Fatal(err)
			}
			if _, err := access.Verify(ctx, token); err != nil {
				t.Fatal("username change invalidated token", err)
			}
			g.Expires = id.MCPNoExpiry
			g.Scopes = []string{"read", "media"}
			if _, e = access.Issue(ctx, actor, grant.ID, g); e != nil {
				t.Fatal(e)
			}
			grant, e = access.Verify(ctx, token)
			if e != nil || !grant.Allows("media") || grant.Expires != id.MCPNoExpiry {
				t.Fatal("scope update", e)
			}
			if _, err := f.identity.ChangePassword(ctx, id.ChangePasswordCommand{UserID: actor, CurrentPassword: "original passphrase", NewPassword: "new secure passphrase"}); err != nil {
				t.Fatal(err)
			}
			if _, err := access.Verify(ctx, token); err != nil {
				t.Fatal("password change invalidated permanent token", err)
			}
			g.Rotate = true
			next, e := access.Issue(ctx, actor, grant.ID, g)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = access.Verify(ctx, token); e == nil {
				t.Fatal("rotated token still accepted")
			}
			if rotated, err := access.Verify(ctx, next); err != nil || rotated.Expires != id.MCPNoExpiry {
				t.Fatal("rotation lost permanent grant", err)
			}
			if e = access.Store.Revoke(ctx, actor, grant.ID); e != nil {
				t.Fatal(e)
			}
			if _, e = access.Verify(ctx, next); e == nil {
				t.Fatal("revoked token still accepted")
			}
			store := infra.Store{DB: f.db}
			s := ai.New(store, infra.NewProvider(base64.StdEncoding.EncodeToString(make([]byte, 32)), ""), nil)
			view, e := s.Config(ctx)
			if e != nil || view.Chat || view.HasKey {
				t.Fatal(e)
			}
			in := ai.Input{Settings: view.Settings, Key: "fixture-key"}
			if e = s.Save(ctx, in); e != nil {
				t.Fatal(e)
			}
			if e = s.Save(ctx, in); !errors.Is(e, ai.Conflict) {
				t.Fatal(e)
			}
			c, k, e := store.Load(ctx)
			if e != nil || k == "" || k == in.Key {
				t.Fatal("secret storage")
			}
			c.URL = "https://example.com/v1"
			if s.Save(ctx, ai.Input{Settings: c}) == nil {
				t.Fatal("key forwarded across endpoints")
			}
			c.Minute = 2
			c.Total = 3
			now := time.Now().UTC()
			var wg sync.WaitGroup
			var successes atomic.Int32
			for range 8 {
				wg.Go(func() {
					e := store.Reserve(ctx, "chat", "one", c, now)
					if e == nil {
						successes.Add(1)
					} else if !errors.Is(e, ai.Limited) {
						t.Error(e)
					}
				})
			}
			wg.Wait()
			if successes.Load() != 2 {
				t.Fatal(successes.Load())
			}
			if e = store.Reserve(ctx, "chat", "two", c, now); e != nil {
				t.Fatal("failed reservation consumed global quota", e)
			}
			if !errors.Is(store.Reserve(ctx, "chat", "three", c, now), ai.Limited) {
				t.Fatal("global quota")
			}
		})
	}
}

func TestCallMetricsStorage(t *testing.T) {
	for _, db := range []string{"sqlite", "postgres"} {
		t.Run(db, func(t *testing.T) {
			f := organizationFixture(t, db)
			models := infra.Store{DB: f.db}
			tools := idinfra.MCPStore{DB: f.db}
			now := time.Now().UTC()
			start := now.Unix()
			duration := int64(0)
			input, output := 11, 4
			if err := models.Reserve(f.ctx, "summary", "", ai.Settings{}, now); err != nil {
				t.Fatal(err)
			}
			if err := models.Finish(f.ctx, ai.Call{ID: "model", Created: start, Kind: "summary", Tokens: 15, InputTokens: &input, OutputTokens: &output, Success: true}); err != nil {
				t.Fatal(err)
			}
			if err := tools.Log(f.ctx, id.MCPLog{ID: "tool", TokenID: "key", Created: start, Success: true, DurationMS: &duration, Impact: "edit", Added: &input, Removed: &output}, nil); err != nil {
				t.Fatal(err)
			}
			if err := tools.Log(f.ctx, id.MCPLog{ID: "earlier", Created: start - 1}, nil); err != nil {
				t.Fatal(err)
			}
			var calls []ai.Call
			if err := models.VisitCalls(f.ctx, start, start+1, func(c ai.Call) { calls = append(calls, c) }); err != nil {
				t.Fatal(err)
			}
			if len(calls) != 1 || calls[0].InputTokens == nil || calls[0].OutputTokens == nil || *calls[0].InputTokens != input || *calls[0].OutputTokens != output {
				t.Fatalf("token usage lost: %+v", calls)
			}
			var logs []id.MCPLog
			if err := tools.VisitLogs(f.ctx, start, start+1, func(l id.MCPLog) { logs = append(logs, l) }); err != nil {
				t.Fatal(err)
			}
			if len(logs) != 1 || logs[0].DurationMS == nil || *logs[0].DurationMS != 0 || logs[0].Added == nil || logs[0].Removed == nil || *logs[0].Added != input || *logs[0].Removed != output || logs[0].Impact != "edit" {
				t.Fatalf("audit measures lost: %+v", logs)
			}
		})
	}
}
