// Package domain owns article revisions and publication rules.
// Package domain 管理文章版本及发布规则。
package domain

import (
	"errors"
	"regexp"
	"strings"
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
	ID                                      ArticleID
	OrganizationID                          OrganizationID
	OwnerID, EditorID, EditorAgentID        PrincipalID
	Title, Slug, Body, Category, Visibility string
	Tags                                    []string
	Revision, PublishedRevision, Version    int64
}
type Article struct{ state ArticleState }

// RestoreArticle validates persisted structure and detaches collection state.
// RestoreArticle 校验持久化结构并分离集合状态。
func RestoreArticle(s ArticleState) (Article, error) {
	if (s.EditorAgentID != "" && !ValidArticleID(string(s.EditorAgentID))) || (s.EditorID != "" && !ValidArticleID(string(s.EditorID))) || !ValidArticleID(string(s.ID)) || !ValidArticleID(string(s.OrganizationID)) || !ValidArticleID(string(s.OwnerID)) || s.Revision < 1 || s.PublishedRevision < 0 || s.PublishedRevision > s.Revision || s.Version < 1 {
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
func (a *Article) Revise(editor, editorAgent PrincipalID, expected int64, title, slug, body, category string, tags []string, visibility string) error {
	if !ValidArticleID(string(editor)) || (editorAgent != "" && !ValidArticleID(string(editorAgent))) {
		return ErrInvalid
	}
	if expected != a.state.Revision || a.state.Revision >= 9223372036854775806 || a.state.Version >= 9223372036854775806 {
		return ErrConflict
	}
	if err := validate(title, slug, body, category, tags, visibility); err != nil {
		return err
	}
	a.state.EditorID = editor
	a.state.EditorAgentID = editorAgent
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
	case "edit", "propose":
		return management || own || a.state.Visibility == "organization"
	case "publish", "delete", "grant":
		return management || own
	default:
		return false
	}
}

// ValidateProposal validates a candidate without changing an article revision.
// ValidateProposal 校验候选修改，不改变文章版本。
func ValidateProposal(title, body string, base, current int64) error {
	if strings.TrimSpace(title) == "" || utf8.RuneCountInString(title) > 200 || !utf8.ValidString(title) || !utf8.ValidString(body) || len(body) > 512*1024 || base < 1 || base > current {
		return ErrInvalid
	}
	if hasControl(title) {
		return ErrInvalid
	}
	return nil
}

func hasControl(value string) bool {
	for _, r := range value {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

// ValidateProposalMetadata applies the draft's metadata rules to optional proposal properties.
// ValidateProposalMetadata 将草稿元数据规则应用于提案的可选属性。
func ValidateProposalMetadata(category string, tags []string) error {
	return validate("proposal", "proposal", "", category, tags, "private")
}

// ReviewProposal rejects consumed proposals and stale bases before accepting changes.
// ReviewProposal 在接受修改前拒绝已处理提案及过期基础版本。
func ReviewProposal(status string, base, current int64) error {
	if status != "pending" || base != current {
		return ErrConflict
	}
	return nil
}

// RejectProposal permits only pending decisions and requires a bounded plain-text reason, including for stale bases.
// RejectProposal 仅允许处理待审核提案，并要求长度受限的纯文本理由；过期基础版本也可驳回。
func RejectProposal(status, reason string) error {
	if status != "pending" {
		return ErrConflict
	}
	if strings.TrimSpace(reason) == "" || !utf8.ValidString(reason) || utf8.RuneCountInString(reason) > 2000 {
		return ErrInvalid
	}
	for _, r := range reason {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return ErrInvalid
		}
	}
	return nil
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
