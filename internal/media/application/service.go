package application

import (
	"context"
	"errors"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/media/domain"
	org "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type Service struct {
	work   UnitOfWork
	blobs  BlobStore
	limits Limits
}

func New(work UnitOfWork, blobs BlobStore, limits Limits) (*Service, error) {
	if work == nil || blobs == nil || limits.MaxFileBytes < 1 || limits.QuotaBytes < limits.MaxFileBytes || limits.UploadTimeout <= 0 {
		return nil, ErrInvalid
	}
	return &Service{work, blobs, limits}, nil
}
func member(ctx context.Context, tx Transaction, actor, organization string) (string, error) {
	if actor == "" || organization == "" {
		return "", ErrForbidden
	}
	m, err := tx.Memberships.Membership(ctx, org.MembershipRequest{UserID: actor, OrganizationID: organization})
	if err != nil {
		return "", err
	}
	return m.Role, nil
}
func view(a domain.Asset) AssetView {
	s := a.Snapshot()
	return AssetView{ID: s.ID, OrganizationID: s.OrganizationID, OwnerID: s.OwnerID, Name: s.Name, MIME: s.MIME, Kind: s.Kind, Visibility: s.Visibility, Digest: s.Digest, Size: s.Size, Generation: s.Generation}
}
func authorize(ctx context.Context, tx Transaction, actor, organization, id string, write bool) (domain.Asset, error) {
	role, err := member(ctx, tx, actor, organization)
	if err != nil {
		return domain.Asset{}, err
	}
	a, err := tx.Store.Load(ctx, organization, id)
	if err != nil {
		return domain.Asset{}, err
	}
	if !a.CanRead(actor, role) || (write && !a.CanManage(actor, role)) {
		return domain.Asset{}, ErrNotFound
	}
	if _, err = assetSources(ctx, tx, actor, organization, id, false); err != nil {
		return domain.Asset{}, err
	}
	return a, nil
}
func (s *Service) readable(ctx context.Context, q Query, read func(Transaction, Query, string) error) error {
	if len(q.IDs) > 100 || q.Offset < 0 || q.Limit < 0 || q.Limit > 100 {
		return ErrInvalid
	}
	if q.Limit == 0 {
		q.Limit = 50
	}
	return s.work.Within(ctx, func(tx Transaction) error {
		role, e := member(ctx, tx, q.ActorID, q.OrganizationID)
		if e != nil {
			return e
		}
		q.IncludeAll = role == "owner" || role == "admin"

		return read(tx, q, role)
	})
}

func (s *Service) List(ctx context.Context, q Query) (rows []AssetView, err error) {
	if len(q.Search) > 240 || (q.Kind != "" && q.Kind != "image" && q.Kind != "document" && q.Kind != "archive" && q.Kind != "other") || (q.Visibility != "" && q.Visibility != "public" && q.Visibility != "private") {
		return nil, ErrInvalid
	}

	rows = []AssetView{}
	err = s.readable(ctx, q, func(tx Transaction, q Query, role string) error {
		items, e := tx.Store.List(ctx, q)
		if e != nil {
			return e
		}
		for _, a := range items {
			if a.CanRead(q.ActorID, role) {
				item := view(a)
				// List excludes all assets with sources when no groups are readable.
				// 无可读分组时，列表查询已排除所有带来源限制的媒体。
				if len(q.ReadableGroups) > 0 {
					item, e = assetView(ctx, tx, q.ActorID, item)
					if e != nil {
						return e
					}
				}
				rows = append(rows, item)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return
}
func (s *Service) Get(ctx context.Context, actor, org, id string) (result AssetView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		a, e := authorize(ctx, tx, actor, org, id, false)
		if e == nil {
			result, e = assetView(ctx, tx, actor, view(a))
		}
		return e
	})
	return
}

// Begin reserves both latest-byte quota and bounded staging capacity before accepting bytes.
// Begin 在接收字节前同时预留最新字节额度与有界暂存容量。
func (s *Service) Begin(ctx context.Context, c UploadCommand) (result UploadView, err error) {
	if !domain.ValidName(c.Name) || c.Size < 0 || c.Size > s.limits.MaxFileBytes || (c.TextEdit && (c.Size > 1<<20 || !domain.TextName(c.Name))) {
		return result, ErrInvalid
	}
	uploadID, e := cryptoutil.NewID()
	if e != nil {
		return result, e
	}
	key, e := cryptoutil.NewID()
	if e != nil {
		return result, e
	}
	id := c.AssetID
	if id == "" {
		id, e = cryptoutil.NewID()
		if e != nil {
			return result, e
		}
	}
	u := Upload{ID: uploadID, AssetID: id, ObjectKey: key, Name: c.Name, ActorID: c.ActorID, OrganizationID: c.OrganizationID, Size: c.Size, Delta: c.Size, StagingSize: c.Size, ExpectedGeneration: c.ExpectedGeneration, ConfirmPublicReplacement: c.ConfirmPublicReplacement, TextEdit: c.TextEdit, SourceGroups: c.SourceGroups, State: "pending", ExpiresAt: time.Now().UTC().Add(10 * time.Minute)}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := member(ctx, tx, c.ActorID, c.OrganizationID); e != nil {
			return e
		}
		if e := tx.Store.LockPool(ctx, c.OrganizationID); e != nil {
			return e
		}
		if c.AssetID != "" {
			a, e := authorize(ctx, tx, c.ActorID, c.OrganizationID, c.AssetID, true)
			if e != nil {
				return e
			}
			if e = a.CheckReplacement(c.ExpectedGeneration, c.ConfirmPublicReplacement); e != nil {
				return e
			}
			old := a.Snapshot()
			u.Name = old.Name
			u.Delta = max(0, c.Size-old.Size)
			u.StagingSize = max(c.Size, old.Size)
		} else if c.ExpectedGeneration != 0 {
			return ErrInvalid
		}
		var e error
		u.SourceGroups, e = normalizedGroups(u.SourceGroups)
		if e != nil {
			return e
		}
		if e = requireGroups(ctx, tx, c.ActorID, c.OrganizationID, u.SourceGroups); e != nil {
			return e
		}
		return tx.Store.Reserve(ctx, u, s.limits.QuotaBytes, 2*s.limits.QuotaBytes)
	})
	if err == nil {
		result = UploadView{u.ID, u.AssetID, u.ExpiresAt}
	}
	return
}

// StageUpload transfers immutable bytes without changing the visible attachment pointer.
// StageUpload 传输不可变字节，不改变可见附件指针。
func (s *Service) StageUpload(ctx context.Context, actor, organization, id string, body io.Reader) (result UploadView, err error) {
	var u Upload
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := member(ctx, tx, actor, organization); e != nil {
			return e
		}
		var e error
		u, e = tx.Store.Claim(ctx, organization, actor, id, time.Now().UTC())
		if e != nil {
			return e
		}
		if e = requireGroups(ctx, tx, actor, organization, u.SourceGroups); e != nil {
			return e
		}
		if u.ExpectedGeneration > 0 {
			_, e = authorize(ctx, tx, actor, organization, u.AssetID, true)
		}
		return e
	})
	if err != nil {
		return result, err
	}
	transfer, cancel := context.WithTimeout(ctx, s.limits.UploadTimeout)
	defer cancel()
	var info ObjectInfo
	if u.TextEdit {
		var text []byte
		text, err = io.ReadAll(io.LimitReader(body, u.Size+1))
		if err == nil && (int64(len(text)) != u.Size || !utf8.Valid(text) || !domain.TextName(u.Name)) {
			err = ErrInvalid
		}
		if err == nil {
			body = strings.NewReader(string(text))
		}
	}
	if err == nil {
		info, err = s.blobs.Put(transfer, u.ObjectKey, u.Name, u.Size, body)
	}
	if err == nil {
		err = s.work.Within(transfer, func(tx Transaction) error {
			if _, e := member(transfer, tx, actor, organization); e != nil {
				return e
			}
			if e := tx.Store.LockPool(transfer, organization); e != nil {
				return e
			}
			live, e := tx.Store.Upload(transfer, organization, actor, id)
			if e != nil {
				return e
			}
			if live.State != "writing" || !time.Now().Before(live.ExpiresAt) {
				return ErrConflict
			}
			if e = requireGroups(transfer, tx, actor, organization, live.SourceGroups); e != nil {
				return e
			}
			if live.ExpectedGeneration > 0 {
				if _, e = authorize(transfer, tx, actor, organization, live.AssetID, true); e != nil {
					return e
				}
			}
			if e = tx.Store.Stage(transfer, live, info); e != nil {
				return e
			}
			result = UploadView{ID: u.ID, AssetID: u.AssetID, ExpiresAt: u.ExpiresAt}
			return nil
		})
	}
	if err != nil {
		cleanup, done := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer done()
		_ = s.work.Within(cleanup, func(tx Transaction) error {
			if e := tx.Store.LockPool(cleanup, organization); e != nil {
				return e
			}
			return tx.Store.Abandon(cleanup, u, time.Now().UTC())
		})
		return UploadView{}, err
	}
	return
}
func (s *Service) CancelUpload(ctx context.Context, actor, organization, id string) error {
	return s.work.Within(ctx, func(tx Transaction) error {
		if _, e := member(ctx, tx, actor, organization); e != nil {
			return e
		}
		if e := tx.Store.LockPool(ctx, organization); e != nil {
			return e
		}
		u, e := tx.Store.Upload(ctx, organization, actor, id)
		if e != nil {
			return e
		}
		return tx.Store.Abandon(ctx, u, time.Now().UTC())
	})
}
func (s *Service) Update(ctx context.Context, c Mutation) (result AssetView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := member(ctx, tx, c.ActorID, c.OrganizationID); e != nil {
			return e
		}
		if e := tx.Store.LockPool(ctx, c.OrganizationID); e != nil {
			return e
		}
		a, e := authorize(ctx, tx, c.ActorID, c.OrganizationID, c.ID, true)
		if e != nil {
			return e
		}
		if c.Name != "" && c.Visibility != "" {
			return ErrInvalid
		}
		if c.Name != "" {
			e = a.Rename(c.ExpectedGeneration, c.Name)
		} else {
			n, ce := tx.Store.ReferenceCount(ctx, c.ID, true)
			if ce != nil {
				return ce
			}
			e = a.SetVisibility(c.ExpectedGeneration, c.Visibility, n > 0)
		}
		if e != nil {
			return e
		}
		if len(c.SourceGroups) > 0 {
			if e = requireGroups(ctx, tx, c.ActorID, c.OrganizationID, c.SourceGroups); e != nil {
				return e
			}
			if a.Snapshot().Visibility == "public" {
				return ErrForbidden
			}
			if e = tx.Store.AddSources(ctx, c.OrganizationID, c.ID, c.SourceGroups); e != nil {
				return e
			}
		}
		if c.Visibility == "public" {
			groups, e := tx.Store.SourceGroups(ctx, c.OrganizationID, c.ID)
			if e != nil {
				return e
			}
			if len(groups) > 0 {
				return ErrForbidden
			}
		}
		if e = tx.Store.Save(ctx, a, c.ExpectedGeneration); e != nil {
			return e
		}
		if e = tx.Audit.Record(ctx, c.OrganizationID, c.ActorID, "media.update", c.ID); e != nil {
			return e
		}
		result, e = assetView(ctx, tx, c.ActorID, view(a))
		return e
	})
	if err != nil {
		return AssetView{}, err
	}
	return
}
func (s *Service) Delete(ctx context.Context, c Mutation) error {
	return s.work.Within(ctx, func(tx Transaction) error {
		if _, e := member(ctx, tx, c.ActorID, c.OrganizationID); e != nil {
			return e
		}
		if e := tx.Store.LockPool(ctx, c.OrganizationID); e != nil {
			return e
		}
		a, e := authorize(ctx, tx, c.ActorID, c.OrganizationID, c.ID, true)
		if e != nil {
			return e
		}
		if a.Snapshot().Generation != c.ExpectedGeneration {
			return ErrConflict
		}
		n, e := tx.Store.ReferenceCount(ctx, c.ID, false)
		if e != nil {
			return e
		}
		if n > 0 {
			return ErrReferenced
		}
		if e = tx.Store.Delete(ctx, c.OrganizationID, c.ID, c.ExpectedGeneration); e != nil {
			return e
		}
		return tx.Audit.Record(ctx, c.OrganizationID, c.ActorID, "media.delete", c.ID)
	})
}
func (s *Service) Open(ctx context.Context, actor, organization, id string, public bool) (result AssetView, stream io.ReadSeekCloser, err error) {
	return s.OpenDisplay(ctx, actor, organization, id, public, 0, nil)
}

// DisplaySizes bounds the number of cached objects per original.
// DisplaySizes 限制每份原件的缓存副本数量。
func DisplaySizes() []int { return []int{160, 640, 1600} }

// OpenDisplay returns a nil stream on a cache hit only after checking access.
// OpenDisplay 在校验权限后才判断缓存命中，命中时返回空流。
func (s *Service) OpenDisplay(ctx context.Context, actor, organization, id string, public bool, edge int, unchanged func(AssetView) bool) (result AssetView, stream io.ReadSeekCloser, err error) {
	var key string
	err = s.work.Within(ctx, func(tx Transaction) error {
		var a domain.Asset
		var e error
		if public {
			a, e = tx.Store.Load(ctx, "", id)
			if e == nil && a.Snapshot().Visibility != "public" {
				e = ErrNotFound
			}
		} else {
			a, e = authorize(ctx, tx, actor, organization, id, false)
		}
		if e != nil {
			return e
		}
		groups, e := assetSources(ctx, tx, actor, a.Snapshot().OrganizationID, id, public)
		if e != nil {
			return e
		}
		result = view(a)
		result.SourceGroups = groups
		key = a.Snapshot().ObjectKey
		return nil
	})
	if err != nil {
		return
	}
	if edge != 0 {
		if result.Kind != "image" || !slices.Contains(DisplaySizes(), edge) {
			return result, nil, ErrInvalid
		}
		if unchanged != nil && unchanged(result) {
			return
		}
		stream, result.MIME, err = s.blobs.OpenDisplay(ctx, key, edge, ObjectInfo{MIME: result.MIME, Size: result.Size})
	} else {
		stream, err = s.blobs.Open(ctx, key)
	}
	return
}

// ReplaceReferences is called only through a transaction-bound consumer contract.
// ReplaceReferences 仅由绑定消费方事务的契约调用。
func ReplaceReferences(ctx context.Context, tx Transaction, set media.ReferenceSet) error {
	if set.Kind == "" || set.ConsumerID == "" || set.Slot == "" || len(set.AssetIDs) > 256 {
		return ErrInvalid
	}
	role, err := member(ctx, tx, set.ActorID, set.OrganizationID)
	if err != nil {
		return err
	}
	if err = tx.Store.LockPool(ctx, set.OrganizationID); err != nil {
		return err
	}
	for _, id := range set.AssetIDs {
		a, e := tx.Store.Load(ctx, set.OrganizationID, id)
		if e != nil {
			return e
		}
		if !a.CanRead(set.ActorID, role) {
			return ErrNotFound
		}
		if _, e = assetSources(ctx, tx, set.ActorID, set.OrganizationID, id, set.Public); e != nil {
			return e
		}
		if set.Public && a.Snapshot().Visibility != "public" {
			return ErrForbidden
		}
		if set.RequireImage && a.Snapshot().Kind != "image" {
			return ErrInvalid
		}
	}
	return tx.Store.ReplaceReferences(ctx, set.OrganizationID, set.Kind, set.ConsumerID, set.Slot, set.AssetIDs, set.Public)
}

// Sweep releases expired reservations and removes only retired immutable keys after a reader grace period.
// Sweep 释放过期预留，并在读取宽限期后才移除已退役的不可变键。
func (s *Service) Sweep(ctx context.Context) error {
	var keys []string
	err := s.work.Within(ctx, func(tx Transaction) error {
		now := time.Now().UTC()
		expired, e := tx.Store.Expired(ctx, now, 50)
		if e != nil {
			return e
		}
		for _, u := range expired {
			if e = tx.Store.LockPool(ctx, u.OrganizationID); e != nil {
				return e
			}
			if e = tx.Store.Abandon(ctx, u, now); e != nil {
				return e
			}
		}
		keys, e = tx.Store.Garbage(ctx, now.Add(-30*time.Minute), 50)
		return e
	})
	if err != nil {
		return err
	}
	for _, key := range keys {
		if err = s.blobs.Delete(ctx, key); err != nil {
			return err
		}
		if err = s.work.Within(ctx, func(tx Transaction) error { return tx.Store.RemoveGarbage(ctx, key) }); err != nil {
			return err
		}
	}
	return nil
}
func IsClientError(err error) bool {
	return errors.Is(err, ErrInvalid) || errors.Is(err, ErrConflict) || errors.Is(err, ErrNotFound) || errors.Is(err, ErrForbidden) || errors.Is(err, ErrQuota) || errors.Is(err, ErrReferenced)
}
func NormalizeSearch(s string) string { return strings.TrimSpace(s) }
func (s *Service) Count(ctx context.Context, q Query) (n int64, err error) {
	err = s.readable(ctx, q, func(tx Transaction, scope Query, _ string) error { n, err = tx.Store.Count(ctx, scope); return err })
	return
}
