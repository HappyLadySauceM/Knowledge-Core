package application

import (
	"context"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/media/domain"
	"io"
	"strings"
	"unicode/utf8"
)

func asset(v AssetView) contracts.Asset {
	return contracts.Asset{SourceGroups: append([]string(nil), v.SourceGroups...), ID: v.ID, OwnerID: v.OwnerID, Name: v.Name, MIME: v.MIME, Kind: v.Kind, Visibility: v.Visibility, Digest: v.Digest, Size: v.Size, Generation: v.Generation}
}

// ValidateAssetText checks generated drafts without registering or staging bytes.
// ValidateAssetText 校验生成草稿，不登记附件或暂存字节。
func (s *Service) ValidateAssetText(ctx context.Context, name, text string) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if !domain.ValidName(name) || !domain.TextName(name) || len(text) > 1<<20 || !utf8.ValidString(text) {
		return contracts.ErrInvalid
	}
	return nil
}
func (s *Service) ReadAsset(ctx context.Context, r contracts.AssetRequest) (out contracts.Asset, err error) {
	defer func() { err = assetError(err) }()
	v, e := s.Get(ctx, r.ActorID, r.OrganizationID, r.ID)
	return asset(v), e
}
func (s *Service) MutateAsset(ctx context.Context, r contracts.AssetMutation) (out contracts.Asset, err error) {
	defer func() { err = assetError(err) }()
	if r.Action == "commit" {
		u, e := s.CommitUpload(ctx, r.ActorID, r.OrganizationID, r.UploadID)
		return asset(u), e
	}
	c := Mutation{SourceGroups: r.SourceGroups, ActorID: r.ActorID, OrganizationID: r.OrganizationID, ID: r.ID, ExpectedGeneration: r.ExpectedGeneration}
	switch r.Action {
	case "rename":
		c.Name = r.Name
	case "public", "private":
		c.Visibility = r.Action
	case "delete":
		v, e := s.Get(ctx, r.ActorID, r.OrganizationID, r.ID)
		if e != nil {
			return contracts.Asset{}, e
		}
		if e = s.Delete(ctx, c); e != nil {
			return contracts.Asset{}, e
		}
		return asset(v), nil
	default:
		return contracts.Asset{}, ErrInvalid
	}
	v, e := s.Update(ctx, c)
	return asset(v), e
}
func (s *Service) PrepareAsset(ctx context.Context, r contracts.StageRequest) (out contracts.StagedAsset, err error) {
	defer func() { err = assetError(err) }()
	var reader io.Reader
	var size int64
	groups := append([]string(nil), r.SourceGroups...)
	name := r.Name
	if r.Text != nil {
		if r.SourceID != "" || len(*r.Text) > 1<<20 {
			return out, ErrInvalid
		}
		reader = strings.NewReader(*r.Text)
		size = int64(len(*r.Text))
	} else {
		if r.SourceID == "" || r.TargetID == "" {
			return out, ErrInvalid
		}
		source, stream, e := s.Open(ctx, r.ActorID, r.OrganizationID, r.SourceID, false)
		if e != nil {
			return out, e
		}
		defer stream.Close()
		if source.Generation != r.ExpectedSourceGeneration {
			return out, ErrConflict
		}
		groups, e = normalizedGroups(append(groups, source.SourceGroups...))
		if e != nil {
			return out, e
		}
		reader = stream
		size = source.Size
		if name == "" {
			name = source.Name
		}
	}
	u, e := s.Begin(ctx, UploadCommand{SourceGroups: groups, ActorID: r.ActorID, OrganizationID: r.OrganizationID, AssetID: r.TargetID, Name: name, Size: size, ExpectedGeneration: r.ExpectedGeneration, ConfirmPublicReplacement: r.ConfirmPublicReplacement, TextEdit: r.Text != nil})
	if e != nil {
		return out, e
	}
	if _, e = s.StageUpload(ctx, r.ActorID, r.OrganizationID, u.ID, reader); e != nil {
		return out, e
	}
	return contracts.StagedAsset{UploadID: u.ID, AssetID: u.AssetID}, nil
}
func (s *Service) DiscardAsset(ctx context.Context, actor, org, id string) error {
	return s.CancelUpload(ctx, actor, org, id)
}
