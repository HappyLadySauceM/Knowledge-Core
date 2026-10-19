package application

import (
	"context"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
)

// SetGroupReferences pins a saved document revision and stable file IDs without granting new read rights.
// SetGroupReferences 置顶已保存文档修订及稳定文件 ID，不授予额外读取权限。
func (s *Service) SetGroupReferences(ctx context.Context, c GroupReferencesCommand) (out GroupView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		role, e := member(ctx, tx, c.OrganizationID, c.ActorID)
		if e != nil {
			return e
		}
		if e = tx.Store.LockAccess(ctx, c.OrganizationID, false); e != nil {
			return e
		}
		// Resource reads precede the group row lock, matching message/reference lock ordering.
		// 先读取资源再锁群行，与消息及引用路径保持相同锁顺序。
		if len(c.References) > 10 {
			return ErrInvalid
		}
		documents := 0
		for _, r := range c.References {
			if r.Kind == "document" {
				documents++
			}
		}
		if documents > 1 {
			return ErrInvalid
		}
		_, assets, e := resources(ctx, tx, c.OrganizationID, c.ActorID, "", c.References)
		if e != nil {
			return e
		}
		g, e := tx.Store.Group(ctx, c.OrganizationID, c.GroupID, true)
		if e != nil {
			return e
		}
		v := g.Snapshot()
		if e = g.ChangeMetadata(c.ActorID, role == "owner" || role == "admin", c.ExpectedVersion, v.Name, v.Avatar, v.Announcement); e != nil {
			return e
		}
		if e = tx.Store.SaveGroup(ctx, g, c.ExpectedVersion); e != nil {
			return e
		}
		if e = tx.Store.ReplaceGroupReferences(ctx, c.OrganizationID, c.GroupID, c.References); e != nil {
			return e
		}
		if tx.References == nil {
			return ErrUnavailable
		}
		if e = tx.References.Replace(ctx, media.ReferenceSet{OrganizationID: c.OrganizationID, ActorID: c.ActorID, Kind: "group", ConsumerID: c.GroupID, Slot: "pinned", AssetIDs: assets}); e != nil {
			return e
		}
		if e = tx.Audit.Record(ctx, AuditRecord{OrganizationID: c.OrganizationID, ActorID: c.ActorID, Action: "collaboration.group.references.updated", TargetID: c.GroupID}); e != nil {
			return e
		}
		out, e = groupView(ctx, tx, c.GroupID, c.OrganizationID, c.ActorID)
		return e
	})
	if err != nil {
		out = GroupView{}
	}
	return
}
func readableGroupReferences(ctx context.Context, tx Transaction, org, actor, id string) ([]Reference, error) {
	refs, e := tx.Store.GroupReferences(ctx, org, id)
	if e != nil {
		return nil, e
	}
	out := []Reference{}
	for _, r := range refs {
		if _, _, e = resources(ctx, tx, org, actor, "", []Reference{r}); e == nil {
			out = append(out, r)
		}
	}
	return out, nil
}
