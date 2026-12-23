package application

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/domain"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
)

const LinksPageID = domain.LinksPageID

func defaultLinksPage() PageInput {
	return PageInput{Title: "友链", Slug: "_links", Format: "markdown", Layout: "site", Source: "欢迎来串门，也欢迎把你的网站介绍给我。\n\n{{friends}}"}
}

type PageInput struct {
	NoIndex        *bool  `json:"no_index,omitempty"`
	Title          string `json:"title"`
	Slug           string `json:"slug"`
	Format         string `json:"format"`
	Layout         string `json:"layout"`
	Source         string `json:"source"`
	SEOTitle       string `json:"seo_title,omitempty"`
	SEODescription string `json:"seo_description,omitempty"`
}
type PageView struct {
	PageInput
	ID                string    `json:"id"`
	Revision          int64     `json:"revision"`
	PublishedRevision int64     `json:"published_revision,omitempty"`
	Version           int64     `json:"version,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
}
type PageOwner struct{ Org, Actor string }
type PageChange struct {
	ID       string `json:"id"`
	Version  int64  `json:"version"`
	Revision int64  `json:"revision,omitempty"`
}
type PageRepository interface {
	PageState(context.Context, string, string, bool) (domain.PageState, error)
	PageVersion(context.Context, string, int64) (PageView, error)
	PageList(context.Context, string, string) ([]PageView, error)
	SavePage(context.Context, domain.PageState, int64, *PageInput) error
	DeletePage(context.Context, domain.PageState) error
}
type PublicPages interface {
	PublicPages(context.Context, string) ([]PageView, error)
}

func (s *Service) PublicPages(ctx context.Context, slug string) ([]PageView, error) {
	rows, err := s.public.PublicPages(ctx, slug)
	if err == nil && slug != "" && len(rows) == 0 {
		return nil, ErrNotFound
	}
	return rows, err
}
func (s *Service) withPageOwner(ctx context.Context, o PageOwner, f func(Transaction) error) error {
	return s.work.Within(ctx, func(tx Transaction) error {
		role, err := membership(ctx, tx, o.Org, o.Actor)
		if err != nil {
			return err
		}
		if role != "owner" {
			return ErrForbidden
		}
		return f(tx)
	})
}

// Pages lists the current drafts, or revisions when an ID is supplied.
// Pages 返回各页面的最新草稿，指定 ID 时返回该页面的修订列表。
func (s *Service) Pages(ctx context.Context, o PageOwner, id string) (rows []PageView, err error) {
	err = s.withPageOwner(ctx, o, func(tx Transaction) error {
		var e error
		rows, e = tx.Articles.PageList(ctx, o.Org, id)
		return e
	})
	return
}
func (s *Service) Page(ctx context.Context, o PageOwner, id string, rev int64) (v PageView, err error) {
	err = s.withPageOwner(ctx, o, func(tx Transaction) error {
		st, e := tx.Articles.PageState(ctx, o.Org, id, false)
		if id == LinksPageID && rev == 0 && e == ErrNotFound {
			v = PageView{ID: id, PageInput: defaultLinksPage()}
			return nil
		}
		if e != nil {
			return e
		}
		if rev == 0 {
			rev = st.Revision
		}
		v, e = tx.Articles.PageVersion(ctx, id, rev)
		return e
	})
	return
}

var pageAssetURL = regexp.MustCompile(`/api/v1/files/([a-fA-F0-9-]{36})/bytes`)

func pageAssets(source string) []string {
	ids := media.IDs(source)
	for _, m := range pageAssetURL.FindAllStringSubmatch(source, -1) {
		ids = append(ids, m[1])
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// ChangePage commits the snapshot, references and audit in the same transaction.
// ChangePage 在同一事务中保存页面快照、媒体引用和审计。
func (s *Service) ChangePage(ctx context.Context, o PageOwner, action string, c PageChange, in PageInput) (out PageView, err error) {
	builtin := c.ID == LinksPageID
	if action == "reset" {
		if !builtin {
			return out, ErrInvalid
		}
		in = defaultLinksPage()
	}
	firstEdit := builtin && c.Version == 0 && (action == "update" || action == "reset")
	if action == "create" {
		if c.ID != "" || c.Version != 0 {
			return out, ErrInvalid
		}
		c.ID, err = cryptoutil.NewID()
		if err != nil {
			return out, err
		}
	} else if !domain.ValidArticleID(c.ID) || (c.Version < 1 && !firstEdit) {
		return out, ErrInvalid
	}
	err = s.withPageOwner(ctx, o, func(tx Transaction) error {
		p := domain.NewPage(c.ID, o.Org)
		if action != "create" && !firstEdit {
			st, e := tx.Articles.PageState(ctx, o.Org, c.ID, true)
			if e != nil {
				return e
			}
			p, e = domain.RestorePage(st)
			if e != nil {
				return e
			}
		}
		if e := p.CheckVersion(c.Version); e != nil {
			return e
		}
		if in.NoIndex == nil {
			flag := false
			if action == "update" && !firstEdit {
				prev, e := tx.Articles.PageVersion(ctx, c.ID, p.Snapshot().Revision)
				if e != nil {
					return e
				}
				flag = prev.NoIndex != nil && *prev.NoIndex
			}
			in.NoIndex = &flag
		}
		var draft *PageInput
		var slot string
		switch action {
		case "restore", "update", "create", "reset":
			if action == "restore" {
				v, e := tx.Articles.PageVersion(ctx, c.ID, c.Revision)
				if e != nil {
					return e
				}
				in = v.PageInput
			}
			if e := p.Revise(domain.PageRevisionState(in)); e != nil {
				return e
			}
			draft = &in
			slot = "revision:" + strconv.FormatInt(p.Snapshot().Revision, 10)
		case "publish":
			if e := p.Publish(c.Revision); e != nil {
				return e
			}
			v, e := tx.Articles.PageVersion(ctx, c.ID, c.Revision)
			if e != nil {
				return e
			}
			in = v.PageInput
			slot = "published"
		case "unpublish":
			if e := p.Withdraw(); e != nil {
				return e
			}
			slot = "published"
		case "delete":
			if builtin {
				return ErrConflict
			}
			site, e := tx.Articles.Site(ctx)
			if e != nil {
				return e
			}
			if site.bound(c.ID) || p.Snapshot().PublishedRevision > 0 {
				return ErrConflict
			}
			if e = tx.Articles.DeletePage(ctx, p.Snapshot()); e != nil {
				return e
			}
			if e = tx.Media.Remove(ctx, o.Org, "page", c.ID); e != nil {
				return e
			}
		default:
			return ErrInvalid
		}
		if action != "delete" {
			st := p.Snapshot()
			if e := tx.Articles.SavePage(ctx, st, c.Version, draft); e != nil {
				return e
			}
			ids := pageAssets(in.Source)
			if action == "unpublish" {
				ids = nil
			}
			if e := tx.Media.Replace(ctx, media.ReferenceSet{OrganizationID: o.Org, ActorID: o.Actor, Kind: "page", ConsumerID: c.ID, Slot: slot, AssetIDs: ids, Public: action == "publish"}); e != nil {
				return e
			}
			v, e := tx.Articles.PageVersion(ctx, c.ID, st.Revision)
			if e != nil {
				return e
			}
			out = v
		} else {
			out.ID = c.ID
		}
		return tx.Audit.Record(ctx, AuditRecord{o.Org, o.Actor, "content.page." + action, c.ID})
	})
	return
}

func (v Site) bindings() []string {
	ids := []string{}
	if v.AboutPageID != "" {
		ids = append(ids, v.AboutPageID)
	}
	for _, links := range [][]FooterLink{v.Navigation, v.FooterLinks, v.BottomLinks} {
		for _, l := range links {
			if l.PageID != "" {
				ids = append(ids, l.PageID)
			}
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}
func (v Site) bound(id string) bool { return slices.Contains(v.bindings(), id) }
func (v Site) validateLinks() error {
	if v.AboutPageID == LinksPageID || v.AboutPageID != "" && !domain.ValidArticleID(v.AboutPageID) || len(v.Navigation) > 24 || len(v.BottomLinks) > 24 {
		return ErrInvalid
	}
	for kind, links := range [][]FooterLink{v.Navigation, v.FooterLinks, v.BottomLinks} {
		for _, l := range links {
			if kind != 1 && l.Preview || !slices.Contains([]string{"", "home", "file", "folder", "tags", "archive", "info", "link", "search", "user", "star", "book", "rss"}, l.Icon) || l.PageID == LinksPageID {
				return ErrInvalid
			}
			url := l.URL
			if l.PageID != "" {
				if url != "" || !domain.ValidArticleID(l.PageID) {
					return ErrInvalid
				}
				url = "/"
			}
			if !domain.ValidFooterLink(l.Group, l.Label, url) {
				return ErrInvalid
			}
		}
	}
	return nil
}
