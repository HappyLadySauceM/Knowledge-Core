package knowledge

import (
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	app "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/application"
)

func domain(v app.DomainView) v1.KnowledgeDomainResponse {
	return v1.KnowledgeDomainResponse{ID: v.ID, OrganizationID: v.OrganizationID, Name: v.Name, Description: v.Description, Aliases: append([]string{}, v.Aliases...), Maintainers: append([]string{}, v.Maintainers...), Policy: v.Policy, Archived: v.Archived, Version: v.Version}
}
func content(v app.Content) v1.KnowledgeContent {
	out := v1.KnowledgeContent{Conclusion: v.Conclusion, Evidence: v.Evidence, Scope: v.Scope, Example: v.Example, Questions: append([]string{}, v.Questions...), Fragments: []v1.KnowledgeFragment{}}
	for _, f := range v.Fragments {
		out.Fragments = append(out.Fragments, v1.KnowledgeFragment{ID: f.ID, Title: f.Title, Text: f.Text, SourceMessageIDs: append([]string{}, f.SourceMessageIDs...)})
	}
	return out
}
func contentCommand(v v1.KnowledgeContent) app.Content {
	out := app.Content{Conclusion: v.Conclusion, Evidence: v.Evidence, Scope: v.Scope, Example: v.Example, Questions: append([]string{}, v.Questions...)}
	for _, f := range v.Fragments {
		out.Fragments = append(out.Fragments, app.Fragment{ID: f.ID, Title: f.Title, Text: f.Text, SourceMessageIDs: append([]string{}, f.SourceMessageIDs...)})
	}
	return out
}
func sources(values []app.Source) []v1.KnowledgeSource {
	out := []v1.KnowledgeSource{}
	for _, s := range values {
		r := v1.KnowledgeSource{GroupID: s.GroupID, MessageIDs: append([]string{}, s.MessageIDs...), References: []v1.MessageReference{}}
		for _, v := range s.References {
			r.References = append(r.References, v1.MessageReference{Kind: v.Kind, ID: v.ID, Revision: v.Revision})
		}
		out = append(out, r)
	}
	return out
}
func sourceCommands(values []v1.KnowledgeSource) []app.Source {
	out := []app.Source{}
	for _, s := range values {
		r := app.Source{GroupID: s.GroupID, MessageIDs: append([]string{}, s.MessageIDs...)}
		for _, v := range s.References {
			r.References = append(r.References, app.Reference{Kind: v.Kind, ID: v.ID, Revision: v.Revision})
		}
		out = append(out, r)
	}
	return out
}
func candidate(v app.CandidateView) v1.KnowledgeCandidateResponse {
	return v1.KnowledgeCandidateResponse{ID: v.ID, OrganizationID: v.OrganizationID, DomainID: v.DomainID, InitiatorID: v.InitiatorID, Change: v.Change, Reason: v.Reason, Status: v.Status, ReviewReason: v.ReviewReason, SkillInstruction: v.SkillInstruction, Content: content(v.Content), Sources: sources(v.Sources), Base: v1.KnowledgeBase{KnowledgeID: v.Base.KnowledgeID, SkillID: v.Base.SkillID, Knowledge: v.Base.Knowledge, Document: v.Base.Document, Skill: v.Base.Skill, Domain: v.Base.Domain}, Applied: v1.KnowledgeApplied{KnowledgeID: v.Applied.KnowledgeID, SkillID: v.Applied.SkillID, Knowledge: v.Applied.Knowledge, Document: v.Applied.Document, Skill: v.Applied.Skill, FromDocument: v.Applied.FromDocument}, Version: v.Version, KnowledgeApplied: v.KnowledgeApplied, Edited: v.Edited, SkillEdited: v.SkillEdited}
}
func entry(v app.EntryView) v1.KnowledgeEntryResponse {
	return v1.KnowledgeEntryResponse{ID: v.ID, OrganizationID: v.OrganizationID, DomainID: v.DomainID, DocumentID: v.DocumentID, Title: v.Title, Status: v.Status, Version: v.Version, Revision: v.Revision, DocumentRevision: v.DocumentRevision, Helpful: v.Helpful, Content: content(v.Content), Sources: sources(v.Sources)}
}
func skill(v app.SkillView) v1.KnowledgeSkillResponse {
	out := v1.KnowledgeSkillResponse{ID: v.ID, OrganizationID: v.OrganizationID, DomainID: v.DomainID, Name: v.Name, Description: v.Description, Instruction: v.Instruction, Status: v.Status, Builtin: v.Builtin, Version: v.Version, Revision: v.Revision, Sources: sources(v.Sources), Knowledge: []v1.KnowledgePin{}}
	for _, p := range v.Knowledge {
		out.Knowledge = append(out.Knowledge, v1.KnowledgePin{ID: p.ID, Version: p.Version})
	}
	return out
}
func extractionView(v app.ExtractionView) v1.KnowledgeExtractionResponse {
	return v1.KnowledgeExtractionResponse{ID: v.ID, GroupID: v.GroupID, InitiatorID: v.InitiatorID, AgentID: v.AgentID, RunID: v.RunID, Trigger: v.Trigger, Status: v.Status, Failure: v.Failure, After: v.After, Through: v.Through, Version: v.Version, MessageIDs: append([]string{}, v.MessageIDs...), CandidateIDs: append([]string{}, v.CandidateIDs...), CreatedAt: v.CreatedAt.UnixMilli(), FinishedAt: v.FinishedAt.UnixMilli()}
}
func extractionConfigurationView(v app.ExtractionConfigurationView) v1.KnowledgeExtractionConfigurationResponse {
	return v1.KnowledgeExtractionConfigurationResponse{AgentID: v.AgentID, UpdatedBy: v.UpdatedBy, Version: v.Version}
}
func quietWindowView(v app.QuietWindowView) v1.KnowledgeQuietWindowResponse {
	return v1.KnowledgeQuietWindowResponse{GroupID: v.GroupID, AuthorizerID: v.AuthorizerID, Enabled: v.Enabled, Version: v.Version}
}
func feedback(v app.FeedbackView) v1.KnowledgeFeedbackResponse {
	return v1.KnowledgeFeedbackResponse{ID: v.ID, ActorID: v.ActorID, Reason: v.Reason, CandidateID: v.CandidateID, Revision: v.Revision, Helpful: v.Helpful, CreatedAt: v.CreatedAt}
}
