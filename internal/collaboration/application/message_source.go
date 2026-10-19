package application

import (
	"context"
	"encoding/json"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/domain"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	"sort"
)

func messageSource(ctx context.Context, tx Transaction, r contracts.MessageSourceOrigin, actor string) (domain.Message, error) {
	if _, e := member(ctx, tx, r.OrganizationID, actor); e != nil {
		return domain.Message{}, ErrForbidden
	}
	if e := tx.Store.LockAccess(ctx, r.OrganizationID, false); e != nil {
		return domain.Message{}, e
	}
	g, e := tx.Store.Group(ctx, r.OrganizationID, r.GroupID, false)
	if e != nil || !g.CanRead(actor) {
		return domain.Message{}, ErrNotFound
	}
	m, e := tx.Store.Message(ctx, r.OrganizationID, r.GroupID, r.MessageID)
	if e != nil {
		return m, e
	}
	v := m.Snapshot()
	for _, gid := range v.SourceGroups {
		g, e := tx.Store.Group(ctx, r.OrganizationID, gid, false)
		if e != nil || !g.CanRead(actor) {
			return m, ErrNotFound
		}
	}
	if _, _, e = resources(ctx, tx, r.OrganizationID, actor, v.Body, referenceViews(v.References)); e != nil {
		return m, ErrNotFound
	}
	return m, nil
}
func CaptureMessageSource(ctx context.Context, tx Transaction, r contracts.MessageSourceOrigin, actor string) (contracts.MessageSource, error) {
	m, e := messageSource(ctx, tx, r, actor)
	if e != nil {
		return contracts.MessageSource{}, e
	}
	v := m.Snapshot()
	groups := map[string]bool{r.GroupID: true}
	for _, id := range v.SourceGroups {
		groups[id] = true
	}
	docs := []content.Document{}
	assets := []media.Asset{}
	ids := media.IDs(v.Body)
	for _, ref := range v.References {
		if ref.Kind == "document" {
			d, e := tx.Documents.ReadDocument(ctx, content.DocumentRequest{OrganizationID: r.OrganizationID, ActorID: actor, ID: ref.ID, Revision: ref.Revision})
			if e != nil {
				return contracts.MessageSource{}, ErrNotFound
			}
			docs = append(docs, d)
			ids = append(ids, media.IDs(d.Body)...)
			for _, gid := range d.SourceGroups {
				groups[gid] = true
			}
		} else {
			ids = append(ids, ref.ID)
		}
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		a, e := tx.Assets.ReadAsset(ctx, media.AssetRequest{OrganizationID: r.OrganizationID, ActorID: actor, ID: id})
		if e != nil {
			return contracts.MessageSource{}, ErrNotFound
		}
		assets = append(assets, a)
		for _, gid := range a.SourceGroups {
			groups[gid] = true
		}
	}
	if len(groups) > 16 || len(assets) > 256 {
		return contracts.MessageSource{}, ErrInvalid
	}
	data, e := json.Marshal(struct {
		Message   MessageView
		Documents []content.Document
		Assets    []media.Asset
	}{messageView(v), docs, assets})
	if e != nil || len(data) > 512<<10 {
		return contracts.MessageSource{}, ErrInvalid
	}
	out := contracts.MessageSource{Origin: r, Body: string(data)}
	for _, d := range docs {
		out.DocumentReferences = append(out.DocumentReferences, contracts.MessageSourceDocument{ID: d.ID, Revision: d.Revision})
	}
	for _, a := range assets {
		out.AssetIDs = append(out.AssetIDs, a.ID)
	}
	sort.Strings(out.AssetIDs)
	for gid := range groups {
		out.SourceGroups = append(out.SourceGroups, gid)
	}
	sort.Strings(out.SourceGroups)
	return out, nil
}
func CheckMessageSource(ctx context.Context, tx Transaction, c contracts.MessageSource, actor string) error {
	if len(c.Body) == 0 || len(c.Body) > 512<<10 || len(c.SourceGroups) == 0 || len(c.SourceGroups) > 16 {
		return ErrInvalid
	}
	current, e := CaptureMessageSource(ctx, tx, c.Origin, actor)
	if e != nil {
		return e
	}
	permitted := map[string]bool{}
	for _, id := range c.SourceGroups {
		permitted[id] = true
	}
	for _, id := range current.SourceGroups {
		if !permitted[id] {
			return ErrConflict
		}
	}
	found := false
	for _, id := range c.SourceGroups {
		if id == c.Origin.GroupID {
			found = true
		}
		g, e := tx.Store.Group(ctx, c.Origin.OrganizationID, id, false)
		if e != nil || !g.CanRead(actor) {
			return ErrNotFound
		}
	}
	if !found {
		return ErrInvalid
	}
	return nil
}
