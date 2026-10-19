package application

import (
	"context"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	"strconv"
)

func document(v ArticleView) contracts.Document {
	return contracts.Document{SourceGroups: append([]string(nil), v.SourceGroups...), ID: v.ID, OrganizationID: v.OrganizationID, OwnerID: v.OwnerID, EditorID: v.EditorID, EditorAgentID: v.EditorAgentID, Title: v.Title, Slug: v.Slug, Body: v.Body, Category: v.Category, Visibility: v.Visibility, Tags: append([]string(nil), v.Tags...), Revision: v.Revision, PublishedRevision: v.PublishedRevision, Version: v.Version}
}
func (s *Service) ReadDocument(ctx context.Context, r contracts.DocumentRequest) (contracts.Document, error) {
	out, err := s.readDocument(ctx, r)
	return out, documentError(err)
}
func (s *Service) readDocument(ctx context.Context, r contracts.DocumentRequest) (contracts.Document, error) {
	action := r.Action
	if action == "" {
		action = "read"
	}
	if action == "metadata" {
		action = "edit"
	}
	if action == "proposal" {
		action = "propose"
	}
	if action != "read" && action != "edit" && action != "propose" && action != "publish" {
		return contracts.Document{}, ErrInvalid
	}
	var out contracts.Document
	err := s.work.Within(ctx, func(tx Transaction) error {
		a, e := loadAuthorized(ctx, tx, r.OrganizationID, r.ID, r.ActorID, action)
		if e != nil {
			return e
		}
		v := view(a)
		v.SourceGroups, e = tx.Articles.SourceGroups(ctx, r.OrganizationID, r.ID, "draft")
		if e != nil {
			return e
		}
		if r.Revision < 0 || (r.Revision > 0 && action != "read") {
			return ErrInvalid
		}
		if r.Revision > 0 {
			historical, e := tx.Articles.Revision(ctx, r.OrganizationID, r.ID, r.Revision)
			if e != nil {
				return e
			}
			groups, e := tx.Articles.SourceGroups(ctx, r.OrganizationID, r.ID, "revision:"+strconv.FormatInt(r.Revision, 10))
			if e != nil {
				return e
			}
			if e = requireGroups(ctx, tx, r.OrganizationID, r.ActorID, groups); e != nil {
				return ErrNotFound
			}
			historical.SourceGroups, e = sourceUnion(v.SourceGroups, groups)
			if e != nil {
				return e
			}
			historical.Version = v.Version
			historical.PublishedRevision = v.PublishedRevision
			v = historical
		}
		out = document(v)
		return nil
	})
	if err != nil {
		return contracts.Document{}, err
	}
	return out, nil
}

type boundWork struct{ tx Transaction }

func (w boundWork) Within(ctx context.Context, fn func(Transaction) error) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	return fn(w.tx)
}

// MutateDocument reuses normal application rules inside one explicit caller-bound transaction.
// MutateDocument 在单个显式绑定事务内复用普通应用规则。
func (s *Service) MutateDocument(ctx context.Context, r contracts.DocumentMutation) (out contracts.DocumentResult, err error) {
	defer func() { err = documentError(err) }()
	err = s.work.Within(ctx, func(tx Transaction) error {
		local := New(boundWork{tx}, nil)
		value := func(v *string, fallback string) string {
			if v != nil {
				return *v
			}
			return fallback
		}
		if r.Action == "create" {
			if r.ID != "" || r.ExpectedVersion != 0 || r.ExpectedRevision != 0 || r.Title == nil || r.Slug == nil || r.Body == nil {
				return ErrInvalid
			}
			tags := []string{}
			if r.Tags != nil {
				tags = *r.Tags
			}
			v, e := local.Create(ctx, ArticleCommand{SourceGroups: r.SourceGroups, ActorID: r.ActorID, AgentID: r.AgentID, OrganizationID: r.OrganizationID, Title: *r.Title, Slug: *r.Slug, Body: *r.Body, Category: value(r.Category, ""), Tags: tags, Visibility: "private"})
			if e != nil {
				return e
			}
			out.Document = document(v)
			return nil
		}
		v, e := local.Get(ctx, ArticleQuery{ActorID: r.ActorID, OrganizationID: r.OrganizationID, ID: r.ID})
		if e != nil {
			return e
		}
		if r.ExpectedVersion < 1 || v.Version != r.ExpectedVersion || v.Revision != r.ExpectedRevision {
			return ErrConflict
		}
		tags := v.Tags
		if r.Tags != nil {
			tags = *r.Tags
		}
		switch r.Action {
		case "edit", "metadata":
			if r.Action == "metadata" && (r.Body != nil || r.Slug != nil) {
				return ErrInvalid
			}
			v, e = local.Revise(ctx, ArticleCommand{SourceGroups: r.SourceGroups, ActorID: r.ActorID, AgentID: r.AgentID, OrganizationID: r.OrganizationID, ID: r.ID, Title: value(r.Title, v.Title), Slug: value(r.Slug, v.Slug), Body: value(r.Body, v.Body), Category: value(r.Category, v.Category), Tags: tags, Visibility: v.Visibility, ExpectedRevision: v.Revision})
		case "proposal":
			if r.Slug != nil {
				return ErrInvalid
			}
			p, pe := local.Propose(ctx, ProposalCommand{SourceGroups: r.SourceGroups, ActorID: r.ActorID, AgentID: r.AgentID, OrganizationID: r.OrganizationID, ArticleID: r.ID, Title: value(r.Title, v.Title), Body: value(r.Body, v.Body), Category: r.Category, Tags: r.Tags, BaseRevision: v.Revision})
			if pe != nil {
				return pe
			}
			out.ProposalID = p.ID
		case "publish":
			if len(r.SourceGroups) > 0 {
				return ErrForbidden
			}
			if r.Title != nil || r.Slug != nil || r.Body != nil || r.Category != nil || r.Tags != nil {
				return ErrInvalid
			}
			e = local.Publish(ctx, PublishCommand{ActorID: r.ActorID, OrganizationID: r.OrganizationID, ID: r.ID, ExpectedRevision: v.Revision})
			if e == nil {
				v, e = local.Get(ctx, ArticleQuery{ActorID: r.ActorID, OrganizationID: r.OrganizationID, ID: r.ID})
			}
		default:
			return ErrInvalid
		}
		if e != nil {
			return e
		}
		out.Document = document(v)
		return nil
	})
	if err != nil {
		return contracts.DocumentResult{}, err
	}
	return
}
