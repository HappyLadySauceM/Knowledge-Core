package application

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/domain"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"sort"
	"strconv"
	"strings"
	"time"
)

func replyOrigin(ctx context.Context, tx Transaction, r contracts.ReplyOrigin, actor string) (domain.Group, domain.Message, error) {
	if _, e := member(ctx, tx, r.OrganizationID, actor); e != nil {
		return domain.Group{}, domain.Message{}, ErrForbidden
	}
	if e := tx.Store.LockAccess(ctx, r.OrganizationID, false); e != nil {
		return domain.Group{}, domain.Message{}, e
	}
	g, e := tx.Store.Group(ctx, r.OrganizationID, r.GroupID, false)
	if e != nil || !g.CanRead(actor) || !g.CanRead(r.InitiatorID) || !g.HasAgent(r.AgentID) {
		return domain.Group{}, domain.Message{}, ErrNotFound
	}
	m, e := tx.Store.Message(ctx, r.OrganizationID, r.GroupID, r.MessageID)
	if e != nil {
		return g, m, e
	}
	v := m.Snapshot()
	if v.AuthorKind != "human" || v.AuthorID != r.InitiatorID {
		return g, m, ErrForbidden
	}
	mentioned := false
	for _, p := range v.Mentions {
		if p.Kind == "agent" && p.ID == r.AgentID {
			mentioned = true
		}
	}
	if !mentioned {
		return g, m, ErrForbidden
	}
	return g, m, nil
}

func CaptureReply(ctx context.Context, tx Transaction, r contracts.ReplyOrigin) (contracts.ReplyContext, error) {
	_, origin, e := replyOrigin(ctx, tx, r, r.InitiatorID)
	if e != nil {
		return contracts.ReplyContext{}, e
	}
	rows, e := tx.Store.Messages(ctx, Query{OrganizationID: r.OrganizationID, GroupID: r.GroupID, Before: origin.Snapshot().Sequence + 1, Limit: 20})
	if e != nil {
		return contracts.ReplyContext{}, e
	}
	out := contracts.ReplyContext{Origin: r}
	var views []MessageView
	seen := map[string]bool{}
	groupIDs := map[string]bool{r.GroupID: true}
	budget := 0
	pins, e := readableGroupReferences(ctx, tx, r.OrganizationID, r.InitiatorID, r.GroupID)
	if e != nil {
		return contracts.ReplyContext{}, e
	}
	for _, ref := range pins {
		key := ref.Kind + ref.ID + strconv.FormatInt(ref.Revision, 10)
		seen[key] = true
		out.References = append(out.References, contracts.ReplyReference{Kind: ref.Kind, ID: ref.ID, Revision: ref.Revision})
	}
	// Keep the newest bounded window, including the original human message; never include future messages.
	// 固定最新有界窗口并包含原始人类消息，绝不读取该消息之后的内容。
	for i := len(rows) - 1; i >= 0; i-- {
		v := rows[i].Snapshot()
		if budget+len(v.Body) > 384<<10 {
			break
		}
		budget += len(v.Body)
		out.MessageIDs = append([]string{v.ID}, out.MessageIDs...)
		views = append([]MessageView{messageView(v)}, views...)
		for _, id := range v.SourceGroups {
			groupIDs[id] = true
		}
		for _, ref := range v.References {
			key := ref.Kind + ref.ID + strconv.FormatInt(ref.Revision, 10)
			if !seen[key] {
				seen[key] = true
				out.References = append(out.References, contracts.ReplyReference{Kind: ref.Kind, ID: ref.ID, Revision: ref.Revision})
			}
		}
	}
	if len(out.MessageIDs) == 0 || len(out.References) > 30 || len(groupIDs) > 16 {
		return contracts.ReplyContext{}, ErrInvalid
	}
	var documents []content.Document
	var assets []media.Asset
	assetIDs := []string{}
	for _, v := range views {
		assetIDs = append(assetIDs, media.IDs(v.Body)...)
	}
	for _, ref := range out.References {
		if ref.Kind == "document" {
			d, e := tx.Documents.ReadDocument(ctx, content.DocumentRequest{OrganizationID: r.OrganizationID, ActorID: r.InitiatorID, ID: ref.ID, Revision: ref.Revision})
			if e != nil {
				// References unreadable to the initiator are dropped instead of blocking
				// the reply window for every other group member.
				// 发起人不可读的引用被丢弃，不阻断其他群成员的回复窗口。
				continue
			}
			for _, gid := range d.SourceGroups {
				groupIDs[gid] = true
			}
			documents = append(documents, d)
			assetIDs = append(assetIDs, media.IDs(d.Body)...)
		} else if ref.Kind == "file" {
			assetIDs = append(assetIDs, ref.ID)
		}
	}
	uniqueAssets := map[string]bool{}
	for _, id := range assetIDs {
		if uniqueAssets[id] {
			continue
		}
		uniqueAssets[id] = true
		if len(uniqueAssets) > 256 {
			return contracts.ReplyContext{}, ErrInvalid
		}
		a, e := tx.Assets.ReadAsset(ctx, media.AssetRequest{OrganizationID: r.OrganizationID, ActorID: r.InitiatorID, ID: id})
		if e != nil {
			continue
		}
		for _, gid := range a.SourceGroups {
			groupIDs[gid] = true
		}
		assets = append(assets, a)
	}
	if len(groupIDs) > 16 {
		return contracts.ReplyContext{}, ErrInvalid
	}
	for gid := range groupIDs {
		out.SourceGroups = append(out.SourceGroups, gid)
	}
	sort.Strings(out.SourceGroups)
	encoded, e := json.Marshal(struct {
		Messages         []MessageView
		Documents        []content.Document
		Assets           []media.Asset
		PinnedReferences []Reference
	}{views, documents, assets, pins})
	if e != nil || len(encoded) > 512<<10 {
		return contracts.ReplyContext{}, ErrInvalid
	}
	out.Body = string(encoded)
	if e = CheckReply(ctx, tx, out, r.InitiatorID); e != nil {
		return contracts.ReplyContext{}, e
	}
	return out, nil
}
func CheckReply(ctx context.Context, tx Transaction, c contracts.ReplyContext, actor string) error {
	_, origin, e := replyOrigin(ctx, tx, c.Origin, actor)
	if e != nil {
		return e
	}
	if len(c.MessageIDs) == 0 || len(c.MessageIDs) > 20 || len(c.Body) > 512<<10 {
		return ErrInvalid
	}
	last := int64(0)
	found := false
	for _, id := range c.MessageIDs {
		m, e := tx.Store.Message(ctx, c.Origin.OrganizationID, c.Origin.GroupID, id)
		if e != nil {
			return e
		}
		v := m.Snapshot()
		if v.Sequence <= last || v.Sequence > origin.Snapshot().Sequence {
			return ErrInvalid
		}
		last = v.Sequence
		if id == c.Origin.MessageID {
			found = true
		}
		for _, gid := range v.SourceGroups {
			g, e := tx.Store.Group(ctx, c.Origin.OrganizationID, gid, false)
			if e != nil || !g.CanRead(actor) {
				return ErrNotFound
			}
		}
		if _, _, e = resources(ctx, tx, c.Origin.OrganizationID, actor, v.Body, referenceViews(v.References)); e != nil {
			return ErrNotFound
		}
	}
	if !found {
		return ErrInvalid
	}
	if len(c.References) > 30 || len(c.SourceGroups) > 16 {
		return ErrInvalid
	}
	allowed := map[string]bool{}
	for _, gid := range c.SourceGroups {
		allowed[gid] = true
		g, e := tx.Store.Group(ctx, c.Origin.OrganizationID, gid, false)
		if e != nil || !g.CanRead(actor) {
			return ErrNotFound
		}
	}
	for _, ref := range c.References {
		groups, _, e := resources(ctx, tx, c.Origin.OrganizationID, actor, "", []Reference{{Kind: ref.Kind, ID: ref.ID, Revision: ref.Revision}})
		if e != nil {
			return e
		}
		for _, gid := range groups {
			if !allowed[gid] {
				return ErrForbidden
			}
		}
	}
	return nil
}
func CommitReply(ctx context.Context, tx Transaction, c contracts.ReplyContext, runID, body string) (string, error) {
	if strings.TrimSpace(body) == "" || len(body) > 512<<10 {
		return "", ErrInvalid
	}
	if e := CheckReply(ctx, tx, c, c.Origin.InitiatorID); e != nil {
		return "", e
	}
	prior, e := tx.Store.MessageByRun(ctx, c.Origin.OrganizationID, runID)
	if e == nil {
		return prior.Snapshot().ID, nil
	}
	if !errors.Is(e, ErrNotFound) {
		return "", e
	}
	newGroups, assets, e := resources(ctx, tx, c.Origin.OrganizationID, c.Origin.InitiatorID, body, nil)
	if e != nil {
		return "", e
	}
	allowed := map[string]bool{}
	for _, id := range media.IDs(c.Body) {
		allowed[id] = true
	}
	for _, ref := range c.References {
		if ref.Kind == "file" {
			allowed[ref.ID] = true
		}
	}
	for _, id := range assets {
		if !allowed[id] {
			return "", ErrForbidden
		}
	}
	allGroups := map[string]bool{}
	for _, id := range append(append([]string(nil), c.SourceGroups...), newGroups...) {
		allGroups[id] = true
	}
	if len(allGroups) > 16 {
		return "", ErrInvalid
	}
	c.SourceGroups = nil
	for id := range allGroups {
		c.SourceGroups = append(c.SourceGroups, id)
	}
	sort.Strings(c.SourceGroups)
	g, e := tx.Store.Group(ctx, c.Origin.OrganizationID, c.Origin.GroupID, true)
	if e != nil {
		return "", e
	}
	seq, e := tx.Store.NextSequence(ctx, c.Origin.OrganizationID, c.Origin.GroupID)
	if e != nil {
		return "", e
	}
	id, e := cryptoutil.NewID()
	if e != nil {
		return "", e
	}
	m, e := domain.NewAgentMessage(g, domain.MessageState{ID: id, OrganizationID: c.Origin.OrganizationID, GroupID: c.Origin.GroupID, AuthorID: c.Origin.AgentID, AuthorKind: "agent", Body: body, ReplyToID: c.Origin.MessageID, RunID: runID, Sequence: seq, CreatedAt: time.Now().UTC().Truncate(time.Microsecond), SourceGroups: c.SourceGroups}, c.Origin.InitiatorID)
	if e != nil {
		return "", e
	}
	if e = tx.Store.InsertMessage(ctx, m); e != nil {
		return "", e
	}
	if len(assets) > 0 {
		if e = tx.References.Replace(ctx, media.ReferenceSet{OrganizationID: c.Origin.OrganizationID, ActorID: c.Origin.InitiatorID, Kind: "group", ConsumerID: c.Origin.GroupID, Slot: "message:" + id, AssetIDs: assets}); e != nil {
			return "", e
		}
	}
	if e = tx.Audit.Record(ctx, AuditRecord{OrganizationID: c.Origin.OrganizationID, ActorID: c.Origin.InitiatorID, Action: "collaboration.agent.replied", TargetID: id}); e != nil {
		return "", e
	}
	return id, nil
}
