package application

import (
	"context"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/execution/domain"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	"sort"
)

func snapshotSources(s Snapshot) ([]string, error) {
	seen := map[string]bool{}
	if s.Skills != nil {
		for _, id := range s.Skills.SourceGroups {
			seen[id] = true
		}
	}
	if s.Message != nil {
		for _, id := range s.Message.SourceGroups {
			seen[id] = true
		}
	}
	if s.Extraction != nil {
		for _, id := range s.Extraction.SourceGroups {
			seen[id] = true
		}
	}
	if s.Reply != nil {
		for _, id := range s.Reply.SourceGroups {
			seen[id] = true
		}
	}
	for _, d := range s.Documents {
		for _, id := range d.SourceGroups {
			seen[id] = true
		}
	}
	for _, a := range s.Assets {
		for _, id := range a.SourceGroups {
			seen[id] = true
		}
	}
	if len(seen) > 16 {
		return nil, ErrCapacity
	}
	out := make([]string, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	sort.Strings(out)
	return out, nil
}
func unique(ids []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
func taskResources(ctx context.Context, tx Transaction, t domain.Task, actor string) error {
	v := t.Snapshot()
	d := v.Delegation
	if d.Kind == "extraction" {
		return ErrNotFound
	}
	if d.Kind == "reply" {
		if tx.Replies == nil {
			return ErrInvalid
		}
		r, e := tx.Replies.CaptureReply(ctx, collaboration.ReplyOrigin{OrganizationID: v.OrganizationID, InitiatorID: v.InitiatorID, AgentID: v.AgentID, GroupID: d.Targets[0], MessageID: d.Targets[1]})
		if e != nil {
			return ErrNotFound
		}
		return tx.Replies.CheckReply(ctx, r, actor)
	}
	if v.SourceGroupID != "" {
		if tx.MessageSources == nil {
			return ErrNotFound
		}
		if _, e := tx.MessageSources.CaptureMessageSource(ctx, collaboration.MessageSourceOrigin{OrganizationID: v.OrganizationID, GroupID: v.SourceGroupID, MessageID: v.SourceMessageID}, actor); e != nil {
			return ErrNotFound
		}
	}
	documentIDs := append([]string(nil), d.DocumentReferences...)
	assetIDs := append([]string(nil), d.AssetReferences...)
	if d.Kind == "document" {
		documentIDs = append(documentIDs, d.Targets...)
	} else {
		assetIDs = append(assetIDs, d.Targets...)
	}
	if d.ReplacementAssetID != "" {
		assetIDs = append(assetIDs, d.ReplacementAssetID)
	}
	for _, id := range unique(documentIDs) {
		doc, e := tx.Documents.ReadDocument(ctx, content.DocumentRequest{ActorID: actor, OrganizationID: v.OrganizationID, ID: id})
		if e != nil {
			return e
		}
		assetIDs = append(assetIDs, media.IDs(doc.Body)...)
	}
	for _, id := range unique(assetIDs) {
		if _, e := tx.Assets.ReadAsset(ctx, media.AssetRequest{ActorID: actor, OrganizationID: v.OrganizationID, ID: id}); e != nil {
			return e
		}
	}
	return nil
}
