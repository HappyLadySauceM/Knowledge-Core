// Package domain owns article revisions and publication rules.
// Package domain 管理文章版本及发布规则。
package domain

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var ErrInvalid = errors.New("invalid article input")
var ErrConflict = errors.New("article revision conflict")
var ErrForbidden = errors.New("article access denied")
var ErrNotFound = errors.New("article not found")
var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,99}$`)

type ArticleID string
type OrganizationID string
type PrincipalID string

var identifierPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ValidArticleID recognizes canonical nonzero UUID resource identifiers.
// ValidArticleID 识别规范且非零的 UUID 资源标识。
func ValidArticleID(value string) bool {
	return identifierPattern.MatchString(value) && value != "00000000-0000-0000-0000-000000000000"
}

type ArticleState struct {
	SEOTitle       string
	SEODescription string
	NoIndex        bool

	Autosave       bool
	Cover, Summary string
	Properties     string
	CoverPosition  string
	Featured       int
	Closed         bool
	PublishedAt    *time.Time

	ID                                      ArticleID
	OrganizationID                          OrganizationID
	OwnerID, EditorID                       PrincipalID
	Title, Slug, Body, Category, Visibility string
	Tags                                    []string
	Revision, PublishedRevision, Version    int64
}
type Article struct{ state ArticleState }

// RestoreArticle validates persisted structure and detaches collection state.
// RestoreArticle 校验持久化结构并分离集合状态。
func RestoreArticle(s ArticleState) (Article, error) {
	if (s.EditorID != "" && !ValidArticleID(string(s.EditorID))) || !ValidArticleID(string(s.ID)) || !ValidArticleID(string(s.OrganizationID)) || !ValidArticleID(string(s.OwnerID)) || (s.Autosave && s.Revision == s.PublishedRevision) || s.Revision < 1 || s.PublishedRevision < 0 || s.PublishedRevision > s.Revision || s.Version < 1 {
		return Article{}, ErrInvalid
	}
	if err := validate(s.Title, s.Slug, s.Body, s.Category, s.Tags, s.Visibility); err != nil {
		return Article{}, err
	}
	s.Tags = append([]string{}, s.Tags...)
	return Article{state: s}, nil
}
func validate(title, slug, body, category string, tags []string, visibility string) error {
	if !utf8.ValidString(title) || strings.TrimSpace(title) == "" || utf8.RuneCountInString(title) > 200 || !slugPattern.MatchString(slug) || !utf8.ValidString(body) || len(body) > 512*1024 || !utf8.ValidString(category) || utf8.RuneCountInString(category) > 80 || len(tags) > 20 || (visibility != "private" && visibility != "organization") {
		return ErrInvalid
	}
	if hasControl(title) || hasControl(category) {
		return ErrInvalid
	}
	seen := map[string]bool{}
	for _, tag := range tags {
		if hasControl(tag) {
			return ErrInvalid
		}
		if !utf8.ValidString(tag) || strings.TrimSpace(tag) == "" || tag != strings.TrimSpace(tag) || utf8.RuneCountInString(tag) > 40 || seen[tag] {
			return ErrInvalid
		}
		seen[tag] = true
	}
	return nil
}
func NewArticle(s ArticleState) (Article, error) {
	s.Revision = 1
	s.Version = 1
	s.PublishedRevision = 0
	return RestoreArticle(s)
}
func (a Article) Snapshot() ArticleState {
	s := a.state
	s.Tags = append([]string{}, s.Tags...)
	return s
}

// Revise rejects stale drafts before changing any state.
// Revise 在改变状态前拒绝过期草稿。
func (a *Article) Revise(editor PrincipalID, expected int64, title, slug, body, category string, tags []string, visibility string, autosave bool) error {
	if !ValidArticleID(string(editor)) {
		return ErrInvalid
	}
	if expected != a.state.Revision || a.state.Revision >= 9223372036854775806 || a.state.Version >= 9223372036854775806 {
		return ErrConflict
	}
	if err := validate(title, slug, body, category, tags, visibility); err != nil {
		return err
	}
	a.state.Autosave = autosave
	a.state.EditorID = editor
	a.state.Title = strings.TrimSpace(title)
	a.state.Slug = slug
	a.state.Body = body
	a.state.Category = category
	a.state.Tags = append([]string{}, tags...)
	a.state.Visibility = visibility
	a.state.Revision++
	a.state.Version++
	return nil
}
func (a *Article) Publish(expected int64) error {
	if expected != a.state.Revision || a.state.Version >= 9223372036854775806 {
		return ErrConflict
	}
	a.state.Autosave = false
	a.state.PublishedRevision = a.state.Revision
	a.state.Version++
	return nil
}
func (a *Article) Unpublish(expected int64) error {
	if expected < 1 || expected != a.state.Version {
		return ErrConflict
	}
	if a.state.Version >= 9223372036854775806 {
		return ErrConflict
	}
	a.state.PublishedRevision = 0
	a.state.Version++
	return nil
}

// CanAccess intersects membership facts with resource ownership and visibility.
// CanAccess 将成员事实与资源所有权及可见性取交集。
func (a Article) CanAccess(actor, role, action string) bool {
	if role != "owner" && role != "admin" && role != "member" {
		return false
	}
	management := role == "owner" || role == "admin"
	own := string(a.state.OwnerID) == actor
	switch action {
	case "read":
		return management || own || a.state.Visibility == "organization"
	case "edit":
		return management || own || a.state.Visibility == "organization"
	case "publish", "delete", "grant":
		return management || own
	default:
		return false
	}
}

func hasControl(value string) bool {
	for _, r := range value {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

// ValidateSite keeps public display settings bounded and valid UTF-8.
// ValidateSite 使公开展示设置保持长度受限且 UTF-8 有效。
func ValidateSite(title, description string) error {
	if strings.TrimSpace(title) == "" || !utf8.ValidString(title) || !utf8.ValidString(description) || utf8.RuneCountInString(title) > 200 || utf8.RuneCountInString(description) > 2000 {
		return ErrInvalid
	}
	for _, r := range title + description {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return ErrInvalid
		}
	}
	return nil
}

// Presentation validates the metadata that travels with each immutable revision.
// Presentation 校验随各次不可变版本保存的展示信息。
func (a *Article) Presentation(cover, position, summary string, featured int, closed bool) error {
	if (position != "" && position != "top" && position != "bottom") || (cover != "" && !ValidArticleID(cover)) || utf8.RuneCountInString(summary) > 500 || featured < 0 || featured > 3 {
		return ErrInvalid
	}
	a.state.Cover = cover
	a.state.CoverPosition = position
	a.state.Summary = summary
	a.state.Featured = featured
	a.state.Closed = closed
	return nil
}
func TermSlug(s string) bool { return len(s) <= 40 && slugPattern.MatchString(s) }

// SetProperties stores private note metadata with the draft and each revision.
// SetProperties 将私有笔记属性随草稿和各次修订保存。
func (a *Article) SetProperties(raw string) error {
	var obj map[string]json.RawMessage
	if raw != "" && (len(raw) > 65536 || !utf8.ValidString(raw) || json.Unmarshal([]byte(raw), &obj) != nil || obj == nil) {
		return ErrInvalid
	}
	a.state.Properties = raw
	return nil
}

// CheckRevisionDeletion protects both heads of the article history.
// CheckRevisionDeletion 保护文章当前草稿与线上版本。
func (a Article) CheckRevisionDeletion(revision int64) error {
	if revision < 1 {
		return ErrInvalid
	}
	if revision == a.state.Revision || revision == a.state.PublishedRevision {
		return ErrConflict
	}
	if revision > a.state.Revision {
		return ErrNotFound
	}
	return nil
}

// SetSearch preserves omitted fields when older clients save a draft.
// SetSearch 在旧客户端保存草稿时保留未传入的搜索设置。
func (a *Article) SetSearch(title, description *string, noIndex *bool) error {
	if title != nil && utf8.RuneCountInString(*title) > 200 || description != nil && utf8.RuneCountInString(*description) > 2000 {
		return ErrInvalid
	}
	if title != nil {
		a.state.SEOTitle = strings.TrimSpace(*title)
	}
	if description != nil {
		a.state.SEODescription = strings.TrimSpace(*description)
	}
	if noIndex != nil {
		a.state.NoIndex = *noIndex
	}
	return nil
}
