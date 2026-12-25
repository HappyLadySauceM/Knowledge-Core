package domain

import (
	"math"
	"strings"
	"unicode/utf8"
)

const LinksPageID = "00000000-0000-4000-8000-000000000002"

type PageRevisionState struct {
	NoIndex                                                       *bool
	Title, Slug, Format, Layout, Source, SEOTitle, SEODescription string
}

func (v PageRevisionState) Validate() error {
	if v.Format == "bundle" {
		id, ok := strings.CutPrefix(v.Source, "asset:")
		if !ok || !ValidArticleID(id) {
			return ErrInvalid
		}
	} else if v.Format == "hero-link" {
		if v.Slug != "home-hero" || !ValidArticleID(v.Source) {
			return ErrInvalid
		}
	} else if v.Format != "html" && v.Format != "markdown" {
		return ErrInvalid
	}
	if strings.TrimSpace(v.Title) == "" || utf8.RuneCountInString(v.Title) > 200 || (v.Slug != "_links" && !slugPattern.MatchString(v.Slug)) ||
		(v.Layout != "site" && v.Layout != "standalone") ||
		strings.TrimSpace(v.Source) == "" || len(v.Source) > 512<<10 || !utf8.ValidString(v.Source) || strings.ContainsRune(v.Source, 0) ||
		utf8.RuneCountInString(v.SEOTitle) > 200 || utf8.RuneCountInString(v.SEODescription) > 2000 {
		return ErrInvalid
	}
	return nil
}

type PageState struct {
	ID, OrganizationID, Slug, PublicSlug string
	Version, Revision, PublishedRevision int64
}
type Page struct{ state PageState }

func NewPage(id, org string) Page { return Page{PageState{ID: id, OrganizationID: org}} }
func RestorePage(s PageState) (Page, error) {
	if s.Version < 1 || s.Revision < 1 || s.Revision > s.Version || s.PublishedRevision < 0 || s.PublishedRevision > s.Revision || (s.PublishedRevision == 0) != (s.PublicSlug == "") {
		return Page{}, ErrInvalid
	}
	return Page{s}, nil
}
func (p Page) Snapshot() PageState { return p.state }
func (p Page) CheckVersion(expected int64) error {
	if expected != p.state.Version || expected == math.MaxInt64 {
		return ErrConflict
	}
	return nil
}
func (p *Page) Revise(v PageRevisionState) error {
	if (p.state.ID == LinksPageID) != (v.Slug == "_links") {
		return ErrInvalid
	}
	if err := v.Validate(); err != nil {
		return err
	}
	p.state.Slug = v.Slug
	p.state.Revision++
	p.state.Version++
	return nil
}
func (p *Page) Publish(revision int64) error {
	if revision != p.state.Revision || p.state.PublishedRevision == revision {
		return ErrConflict
	}
	p.state.PublicSlug = p.state.Slug
	p.state.PublishedRevision = revision
	p.state.Version++
	return nil
}
func (p *Page) Withdraw() error {
	if p.state.PublishedRevision == 0 {
		return ErrConflict
	}
	p.state.PublishedRevision = 0
	p.state.PublicSlug = ""
	p.state.Version++
	return nil
}
