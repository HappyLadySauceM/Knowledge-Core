package application

import (
	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/domain"
	"slices"
)

func contentState(c Content) domain.ContentState {
	out := domain.ContentState{Conclusion: c.Conclusion, Evidence: c.Evidence, Scope: c.Scope, Example: c.Example, Questions: slices.Clone(c.Questions)}
	for _, f := range c.Fragments {
		out.Fragments = append(out.Fragments, domain.FragmentState{ID: f.ID, Title: f.Title, Text: f.Text, SourceMessageIDs: slices.Clone(f.SourceMessageIDs)})
	}
	return out
}
func contentView(c domain.ContentState) Content {
	out := Content{Conclusion: c.Conclusion, Evidence: c.Evidence, Scope: c.Scope, Example: c.Example, Questions: slices.Clone(c.Questions)}
	for _, f := range c.Fragments {
		out.Fragments = append(out.Fragments, Fragment{ID: f.ID, Title: f.Title, Text: f.Text, SourceMessageIDs: slices.Clone(f.SourceMessageIDs)})
	}
	return out
}
func sourceStates(values []Source) []domain.SourceState {
	out := []domain.SourceState{}
	for _, s := range values {
		v := domain.SourceState{GroupID: s.GroupID, MessageIDs: slices.Clone(s.MessageIDs)}
		for _, r := range s.References {
			v.References = append(v.References, domain.ReferenceState{Kind: r.Kind, ID: r.ID, Revision: r.Revision})
		}
		out = append(out, v)
	}
	return out
}
func sourceViews(values []domain.SourceState) []Source {
	out := []Source{}
	for _, s := range values {
		v := Source{GroupID: s.GroupID, MessageIDs: slices.Clone(s.MessageIDs)}
		for _, r := range s.References {
			v.References = append(v.References, Reference{Kind: r.Kind, ID: r.ID, Revision: r.Revision})
		}
		out = append(out, v)
	}
	return out
}
func domainView(d domain.Domain) DomainView {
	s := d.Snapshot()
	return DomainView{ID: s.ID, OrganizationID: s.OrganizationID, Name: s.Name, Description: s.Description, Policy: s.Policy, Aliases: s.Aliases, Maintainers: s.Maintainers, Archived: s.Archived, Version: s.Version}
}
func candidateView(c domain.Candidate) CandidateView {
	s := c.Snapshot()
	return CandidateView{ID: s.ID, OrganizationID: s.OrganizationID, DomainID: s.DomainID, InitiatorID: s.InitiatorID, Change: s.Change, Reason: s.Reason, Status: s.Status, ReviewReason: s.ReviewReason, SkillInstruction: s.SkillInstruction, Content: contentView(s.Content), Sources: sourceViews(s.Sources), Base: Base{KnowledgeID: s.Base.KnowledgeID, SkillID: s.Base.SkillID, Knowledge: s.Base.Knowledge, Document: s.Base.Document, Skill: s.Base.Skill, Domain: s.Base.Domain}, Applied: Applied{KnowledgeID: s.Applied.KnowledgeID, SkillID: s.Applied.SkillID, Knowledge: s.Applied.Knowledge, Document: s.Applied.Document, Skill: s.Applied.Skill, FromDocument: s.Applied.FromDocument}, Version: s.Version, KnowledgeApplied: s.KnowledgeApplied, Edited: s.Edited, SkillEdited: s.SkillEdited}
}
