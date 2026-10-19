package domain

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

const MaxBodyBytes = 512 << 10

// SameConclusion compares explicit conclusions and scope; new evidence is independent provenance.
// SameConclusion 比较明确结论及适用范围；新增证据独立追加来源，不改写既有正文。
func SameConclusion(a, b ContentState) bool {
	conclusion, scope := strings.TrimSpace(a.Conclusion), strings.TrimSpace(a.Scope)
	return conclusion != "" && scope != "" && conclusion == strings.TrimSpace(b.Conclusion) && scope == strings.TrimSpace(b.Scope)
}

type ReferenceState struct {
	Kind, ID string
	Revision int64
}
type SourceState struct {
	GroupID    string
	MessageIDs []string
	References []ReferenceState
}

func cloneSources(values []SourceState) []SourceState {
	out := slices.Clone(values)
	for i := range out {
		out[i].MessageIDs = slices.Clone(out[i].MessageIDs)
		out[i].References = slices.Clone(out[i].References)
	}
	return out
}
func validateSources(values []SourceState) error {
	if len(values) == 0 || len(values) > 16 {
		return ErrInvalid
	}
	groups := map[string]bool{}
	for _, s := range values {
		if !validID(s.GroupID) || groups[s.GroupID] || len(s.References) > 10 {
			return ErrInvalid
		}
		groups[s.GroupID] = true
		if _, e := uniqueIDs(s.MessageIDs, 50, true); e != nil {
			return e
		}
		refs := map[string]bool{}
		for _, r := range s.References {
			if !validID(r.ID) || (r.Kind != "document" && r.Kind != "file") || (r.Kind == "document" && r.Revision < 1) || (r.Kind == "file" && r.Revision != 0) {
				return ErrInvalid
			}
			key := fmt.Sprintf("%s:%s:%d", r.Kind, r.ID, r.Revision)
			if refs[key] {
				return ErrInvalid
			}
			refs[key] = true
		}
	}
	return nil
}

type FragmentState struct {
	ID, Title, Text  string
	SourceMessageIDs []string
}
type ContentState struct {
	Conclusion, Evidence, Scope, Example string
	Questions                            []string
	Fragments                            []FragmentState
}

func cloneContent(c ContentState) ContentState {
	c.Questions = slices.Clone(c.Questions)
	c.Fragments = slices.Clone(c.Fragments)
	for i := range c.Fragments {
		c.Fragments[i].SourceMessageIDs = slices.Clone(c.Fragments[i].SourceMessageIDs)
	}
	return c
}
func validateContent(c ContentState, formal bool) error {
	if !text(c.Conclusion, 64<<10) || !utf8.ValidString(c.Evidence) || utf8.RuneCountInString(c.Evidence) > 64<<10 || !utf8.ValidString(c.Scope) || utf8.RuneCountInString(c.Scope) > 8000 || !utf8.ValidString(c.Example) || utf8.RuneCountInString(c.Example) > 64<<10 || len(c.Questions) > 20 || len(c.Fragments) > 32 {
		return ErrInvalid
	}
	if formal && (!text(c.Evidence, 64<<10) || !text(c.Scope, 8000)) {
		return ErrInvalid
	}
	for _, q := range c.Questions {
		if !text(q, 2000) {
			return ErrInvalid
		}
	}
	seen := map[string]bool{}
	for _, f := range c.Fragments {
		if !validID(f.ID) || seen[f.ID] || !text(f.Title, 200) || !text(f.Text, 64<<10) {
			return ErrInvalid
		}
		seen[f.ID] = true
		if _, e := uniqueIDs(f.SourceMessageIDs, 50, true); e != nil {
			return e
		}
	}
	limit := 1 << 20
	if formal {
		limit = MaxBodyBytes
	}
	if len(RenderContent(c)) > limit {
		return ErrInvalid
	}
	return nil
}
func RenderContent(c ContentState) string {
	var out strings.Builder
	fmt.Fprintf(&out, "## 结论\n\n%s\n\n## 证据\n\n%s\n\n## 适用范围\n\n%s\n\n## 示例\n\n%s\n", c.Conclusion, c.Evidence, c.Scope, c.Example)
	if len(c.Questions) > 0 {
		out.WriteString("\n## 未决问题\n")
		for _, q := range c.Questions {
			fmt.Fprintf(&out, "\n- %s\n", q)
		}
	}
	for _, f := range c.Fragments {
		fmt.Fprintf(&out, "\n## %s\n\n%s\n", f.Title, f.Text)
	}
	return out.String()
}

type EntryState struct {
	ID, OrganizationID, DomainID, DocumentID, Title, Status string
	Version, Revision, DocumentRevision                     int64
}
type Entry struct{ state EntryState }

func NewEntry(s EntryState) (Entry, error) {
	s.Version = 1
	s.Revision = 1
	s.Status = "active"
	return RestoreEntry(s)
}
func RestoreEntry(s EntryState) (Entry, error) {
	if !validID(s.ID) || !validID(s.OrganizationID) || !validID(s.DomainID) || !validID(s.DocumentID) || !text(s.Title, 200) || s.Version < 1 || s.Revision < 1 || s.DocumentRevision < 1 || (s.Status != "active" && s.Status != "disabled") {
		return Entry{}, ErrInvalid
	}
	return Entry{state: s}, nil
}
func (e Entry) Snapshot() EntryState { return e.state }
func (e *Entry) Advance(expected, documentRevision int64) error {
	if e.state.Status != "active" {
		return ErrForbidden
	}
	if expected != e.state.Version || documentRevision <= e.state.DocumentRevision {
		return ErrConflict
	}
	e.state.Version++
	e.state.Revision++
	e.state.DocumentRevision = documentRevision
	return nil
}
func (e *Entry) SetStatus(expected int64, status string) error {
	if expected != e.state.Version {
		return ErrConflict
	}
	if status != "active" && status != "disabled" {
		return ErrInvalid
	}
	e.state.Status = status
	e.state.Version++
	return nil
}

// KnowledgeVersion contains immutable content; new provenance is stored as independent associations.
// KnowledgeVersion 保存不可变正文；新增来源由独立关联保存，不回写正文历史。
type KnowledgeVersion struct{ state VersionState }
type VersionState struct {
	EntryID                   string
	Version, DocumentRevision int64
	Content                   ContentState
}

func NewKnowledgeVersion(s VersionState) (KnowledgeVersion, error) {
	if !validID(s.EntryID) || s.Version < 1 || s.DocumentRevision < 1 {
		return KnowledgeVersion{}, ErrInvalid
	}
	if e := validateContent(s.Content, true); e != nil {
		return KnowledgeVersion{}, e
	}
	s.Content = cloneContent(s.Content)
	return KnowledgeVersion{state: s}, nil
}
func (v KnowledgeVersion) Snapshot() VersionState {
	s := v.state
	s.Content = cloneContent(s.Content)
	return s
}
