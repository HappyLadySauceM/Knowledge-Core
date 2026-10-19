package assembly_test

import (
	"context"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	app "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	domain "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/domain"
	orgdomain "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
	"testing"
	"time"
)

type collabBoundWork struct{ tx app.Transaction }

func (w collabBoundWork) Within(ctx context.Context, fn func(app.Transaction) error) error {
	return fn(w.tx)
}

type collabAuditFailure struct{}

func (collabAuditFailure) Record(context.Context, app.AuditRecord) error {
	return errors.New("collaboration audit unavailable")
}

type collabFailedWork struct{ app.UnitOfWork }

func (w collabFailedWork) Within(ctx context.Context, fn func(app.Transaction) error) error {
	return w.UnitOfWork.Within(ctx, func(tx app.Transaction) error { tx.Audit = collabAuditFailure{}; return fn(tx) })
}
func TestCollaborationPersistentReadershipBarrierMessagesAndRollback(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, administrator := organizationOwner(t, f)
			newHuman := func(email string) string {
				account := f.account(t, email)
				id := string(account.Snapshot().ID)
				m, e := orgdomain.NewMembership(orgdomain.MembershipID(schemaID(t)), orgdomain.OrganizationID(org), id, orgdomain.RoleMember)
				if e != nil {
					t.Fatal(e)
				}
				if e = f.orgs.InsertMembership(f.ctx, m); e != nil {
					t.Fatal(e)
				}
				return id
			}
			owner := newHuman("group-owner@example.com")
			reader := newHuman("group-reader@example.com")
			work := assembly.NewCollaborationWork(f.db, nil)
			service := app.New(work)
			c := app.GroupCommand{ActorID: owner, OrganizationID: org, Name: "Private facts", Participants: []app.Participant{{ID: owner, Kind: "human"}, {ID: reader, Kind: "human"}}}
			g, e := service.SaveGroup(f.ctx, c)
			if e != nil {
				t.Fatal(e)
			}
			query := app.Query{ActorID: reader, OrganizationID: org, GroupID: g.ID}
			if _, e = service.Group(f.ctx, query); e != nil {
				t.Fatal(e)
			}
			if groups, e := service.ReadableGroups(f.ctx, org, administrator); e != nil || len(groups) != 0 {
				t.Fatal("administrator enumerated private group", groups, e)
			}
			if _, e = service.Group(f.ctx, app.Query{ActorID: administrator, OrganizationID: org, GroupID: g.ID}); !errors.Is(e, app.ErrNotFound) {
				t.Fatal("administrator read private group", e)
			}
			if groups, e := service.Groups(f.ctx, app.Query{ActorID: administrator, OrganizationID: org}); e != nil || len(groups) != 0 {
				t.Fatal("private group label leaked", e)
			}
			var first, second string
			if e = work.Within(f.ctx, func(tx app.Transaction) error {
				if e := tx.Store.LockAccess(f.ctx, org, false); e != nil {
					return e
				}
				group, e := tx.Store.Group(f.ctx, org, g.ID, false)
				if e != nil {
					return e
				}
				for i := 0; i < 2; i++ {
					seq, e := tx.Store.NextSequence(f.ctx, org, g.ID)
					if e != nil {
						return e
					}
					id := schemaID(t)
					if i == 0 {
						first = id
					} else {
						second = id
					}
					m, e := domain.NewHumanMessage(group, domain.MessageState{ID: id, OrganizationID: org, GroupID: g.ID, AuthorID: owner, Body: "Persistent private message", Sequence: seq, CreatedAt: time.Now().In(time.FixedZone("offset", 8*3600))})
					if e != nil {
						return e
					}
					if e = tx.Store.InsertMessage(f.ctx, m); e != nil {
						return e
					}
					stored, e := tx.Store.Message(f.ctx, org, g.ID, id)
					if e != nil {
						return e
					}
					if stored.Snapshot().Body != m.Snapshot().Body {
						return errors.New("message changed")
					}
				}
				return nil
			}); e != nil {
				t.Fatal(e)
			}
			query.Limit = 1
			messages, e := service.Messages(f.ctx, query)
			if e != nil || len(messages) != 1 || messages[0].ID != second {
				t.Fatal("newest page", messages, e)
			}
			query.Before = messages[0].Sequence
			messages, e = service.Messages(f.ctx, query)
			if e != nil || len(messages) != 1 || messages[0].ID != first {
				t.Fatal("history cursor", messages, e)
			}
			if e = service.MarkRead(f.ctx, query, 2); e != nil {
				t.Fatal(e)
			}
			if e = service.MarkRead(f.ctx, query, 1); e != nil {
				t.Fatal(e)
			}
			view, e := service.Group(f.ctx, query)
			if e != nil || view.ReadSequence != 2 || view.LastSequence != 2 {
				t.Fatal("read cursor regressed", view, e)
			}
			if e = service.MarkRead(f.ctx, query, 3); !errors.Is(e, app.ErrInvalid) {
				t.Fatal("read future sequence", e)
			}
			c.ID = g.ID
			c.ExpectedVersion = g.Version
			c.Participants = []app.Participant{{ID: owner, Kind: "human"}}
			failed := app.New(collabFailedWork{work})
			if result, e := failed.SaveGroup(f.ctx, c); e == nil || result.ID != "" {
				t.Fatal("failed audit returned committed group", e)
			}
			if e = service.CheckGroups(f.ctx, contracts.AccessRequest{OrganizationID: org, ActorID: reader, GroupIDs: []string{g.ID}}); e != nil {
				t.Fatal("audit failure removed membership", e)
			}
			if e = work.Within(f.ctx, func(tx app.Transaction) error {
				bound := app.New(collabBoundWork{tx})
				if e := bound.CheckGroups(f.ctx, contracts.AccessRequest{OrganizationID: org, ActorID: reader, GroupIDs: []string{g.ID}}); e != nil {
					return e
				}
				ctx, cancel := context.WithTimeout(f.ctx, 150*time.Millisecond)
				defer cancel()
				done := make(chan error, 1)
				go func() { _, e := service.SaveGroup(ctx, c); done <- e }()
				select {
				case e := <-done:
					if e == nil || ctx.Err() == nil {
						return errors.New("readership changed while consumer transaction held authorization")
					}
				case <-time.After(3 * time.Second):
					return errors.New("revocation did not respect its deadline")
				}
				return nil
			}); e != nil {
				t.Fatal(e)
			}
			updated, e := service.SaveGroup(f.ctx, c)
			if e != nil {
				t.Fatal(e)
			}
			if updated.Version <= g.Version {
				t.Fatal("version did not advance")
			}
			if e = service.CheckGroups(f.ctx, contracts.AccessRequest{OrganizationID: org, ActorID: reader, GroupIDs: []string{g.ID}}); !errors.Is(e, app.ErrForbidden) {
				t.Fatal("removed participant still authorized", e)
			}
			if _, e = service.Messages(f.ctx, query); !errors.Is(e, app.ErrNotFound) {
				t.Fatal("removed participant read history", e)
			}
			if _, e = service.SaveGroup(f.ctx, c); !errors.Is(e, app.ErrConflict) {
				t.Fatal("stale group write accepted", e)
			}
		})
	}
}
