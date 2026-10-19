package application

import (
	"context"
	"encoding/json"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/contracts"
	collab "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	execution "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/contracts"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/domain"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"io"
	"slices"
	"strings"
	"time"
)

type ExtractionCommand struct{ OrganizationID, ActorID, GroupID, Trigger string }
type ExtractionView struct {
	ID, GroupID, InitiatorID, AgentID, RunID, Trigger, Status, Failure string
	After, Through, Version                                            int64
	MessageIDs, CandidateIDs                                           []string
	CreatedAt, FinishedAt                                              time.Time
}

func extractionView(v domain.Extraction) ExtractionView {
	s := v.Snapshot()
	return ExtractionView{ID: s.ID, GroupID: s.GroupID, InitiatorID: s.InitiatorID, AgentID: s.AgentID, RunID: s.RunID, Trigger: s.Trigger, Status: s.Status, Failure: s.Failure, After: s.After, Through: s.Through, Version: s.Version, MessageIDs: s.MessageIDs, CandidateIDs: s.CandidateIDs, CreatedAt: s.CreatedAt, FinishedAt: s.FinishedAt}
}
func (s *Service) RequestExtraction(ctx context.Context, c ExtractionCommand) (out ExtractionView, err error) {
	return s.requestExtraction(ctx, c, time.Now())
}

// requestExtraction accepts the caller's clock so the persistent scan can evaluate due windows consistently.
// requestExtraction 接受调用方时钟，持久扫描可一致评估到期窗口。
func (s *Service) requestExtraction(ctx context.Context, c ExtractionCommand, now time.Time) (out ExtractionView, err error) {
	if c.Trigger != "manual" && c.Trigger != "quiet" {
		return out, ErrInvalid
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if tx.Queue == nil || tx.Windows == nil || tx.Agents == nil {
			return ErrUnavailable
		}
		if e := tx.Queue.LockExtractions(ctx); e != nil {
			return e
		}
		if _, e := tx.Memberships.Membership(ctx, organization.MembershipRequest{OrganizationID: c.OrganizationID, UserID: c.ActorID}); e != nil {
			return ErrForbidden
		}
		config, e := tx.Store.ExtractionConfiguration(ctx, c.OrganizationID)
		if e != nil {
			return e
		}
		configuration := config.Snapshot()
		if configuration.AgentID == "" {
			return ErrUnavailable
		}
		if _, e = tx.Agents.CaptureRuntime(ctx, agent.RuntimeRequest{OrganizationID: c.OrganizationID, InitiatorID: c.ActorID, AgentID: configuration.AgentID}); e != nil {
			return ErrForbidden
		}
		if _, e = begin(ctx, tx, c.OrganizationID, c.ActorID, true); e != nil {
			return e
		}
		current, e := tx.Store.ExtractionConfiguration(ctx, c.OrganizationID)
		if e != nil {
			return e
		}
		if current.Snapshot() != configuration {
			return ErrConflict
		}
		existing, e := tx.Store.Extractions(ctx, Query{OrganizationID: c.OrganizationID, ID: c.GroupID, Status: "queued", ReadableGroups: []string{c.GroupID}, Limit: 1})
		if e != nil {
			return e
		}
		if len(existing) > 0 {
			return ErrConflict
		}
		cursor, e := tx.Store.ExtractionCursor(ctx, c.OrganizationID, c.GroupID)
		if e != nil {
			return e
		}
		window, e := tx.Windows.CaptureWindow(ctx, collab.WindowRequest{OrganizationID: c.OrganizationID, ActorID: c.ActorID, GroupID: c.GroupID, After: cursor, Limit: 50})
		if e != nil {
			return ErrForbidden
		}
		if c.Trigger == "quiet" {
			q, e := tx.Store.QuietWindow(ctx, c.OrganizationID, c.GroupID)
			if e != nil {
				return e
			}
			v := q.Snapshot()
			if !v.Enabled || v.AuthorizerID != c.ActorID {
				return ErrForbidden
			}
			if !domain.QuietDue(window.HeadAt, now) {
				return ErrConflict
			}
		}
		if len(window.Messages) == 0 {
			return ErrConflict
		}
		id, e := cryptoutil.NewID()
		if e != nil {
			return e
		}
		ids := make([]string, 0, len(window.Messages))
		for _, m := range window.Messages {
			ids = append(ids, m.ID)
		}
		record, e := domain.NewExtraction(domain.ExtractionState{ID: id, OrganizationID: c.OrganizationID, GroupID: c.GroupID, InitiatorID: c.ActorID, AgentID: configuration.AgentID, Trigger: c.Trigger, After: window.After, Through: window.Through, MessageIDs: ids, CreatedAt: now})
		if e != nil {
			return e
		}
		if e = tx.Store.SaveExtraction(ctx, record, 0); e != nil {
			return e
		}
		if _, e = tx.Queue.EnqueueExtraction(ctx, execution.ExtractionRequest{OrganizationID: c.OrganizationID, ExtractionID: id, GroupID: c.GroupID, InitiatorID: c.ActorID, AgentID: configuration.AgentID}); e != nil {
			return e
		}
		record, e = tx.Store.Extraction(ctx, c.OrganizationID, id)
		if e != nil {
			return e
		}
		out = extractionView(record)
		return tx.Audit.Record(ctx, AuditRecord{c.OrganizationID, c.ActorID, "knowledge.extraction.requested", id})
	})
	if err != nil {
		return ExtractionView{}, err
	}
	return
}
func (s *Service) CaptureExtraction(ctx context.Context, r contracts.ExtractionRequest) (out contracts.ExtractionContext, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, r.OrganizationID, r.InitiatorID, false); e != nil {
			return e
		}
		record, e := tx.Store.Extraction(ctx, r.OrganizationID, r.ExtractionID)
		if e != nil {
			return e
		}
		v := record.Snapshot()
		if v.Status != "queued" || v.InitiatorID != r.InitiatorID || v.AgentID != r.AgentID {
			return ErrForbidden
		}
		w, e := tx.Windows.CaptureWindow(ctx, collab.WindowRequest{OrganizationID: r.OrganizationID, ActorID: r.InitiatorID, GroupID: v.GroupID, After: v.After, Limit: len(v.MessageIDs)})
		if e != nil {
			return e
		}
		if w.Through != v.Through || len(w.Messages) != len(v.MessageIDs) {
			return ErrConflict
		}
		for i, m := range w.Messages {
			if m.ID != v.MessageIDs[i] {
				return ErrConflict
			}
		}
		raw, e := json.Marshal(w)
		if e != nil || len(raw) > 384<<10 {
			return ErrInvalid
		}
		out = contracts.ExtractionContext{OrganizationID: r.OrganizationID, ExtractionID: r.ExtractionID, InitiatorID: r.InitiatorID, AgentID: r.AgentID, GroupID: v.GroupID, Window: string(raw), SourceGroups: slices.Clone(w.SourceGroups), AssetIDs: slices.Clone(w.AssetIDs)}
		domains, e := tx.Store.Domains(ctx, Query{OrganizationID: r.OrganizationID, Limit: 100})
		if e != nil {
			return e
		}
		for _, d := range domains {
			state := d.Snapshot()
			if !state.Archived {
				out.Domains = append(out.Domains, contracts.ExtractionDomain{ID: state.ID, Name: state.Name, Aliases: state.Aliases, Policy: state.Policy, Version: state.Version})
			}
		}
		for _, id := range r.SkillIDs {
			if _, ok := domain.BuiltinSkill(id); ok {
				continue
			}
			if _, _, e := skillAccess(ctx, tx, r.OrganizationID, r.InitiatorID, id); e != nil {
				return e
			}
			sources, e := tx.Store.Sources(ctx, r.OrganizationID, "skill", id)
			if e != nil {
				return e
			}
			groups, assets, e := checkSources(ctx, tx, r.OrganizationID, r.InitiatorID, sources)
			if e != nil {
				return e
			}
			out.SourceGroups = append(out.SourceGroups, groups...)
			out.AssetIDs = append(out.AssetIDs, assets...)
			for _, source := range sources {
				p := contracts.ExtractionSource{GroupID: source.GroupID, MessageIDs: slices.Clone(source.MessageIDs)}
				for _, ref := range source.References {
					p.References = append(p.References, contracts.ExtractionReference{Kind: ref.Kind, ID: ref.ID, Revision: ref.Revision})
				}
				out.AdditionalSources = append(out.AdditionalSources, p)
			}
		}
		slices.Sort(out.SourceGroups)
		out.SourceGroups = slices.Compact(out.SourceGroups)
		slices.Sort(out.AssetIDs)
		out.AssetIDs = slices.Compact(out.AssetIDs)
		data, e := json.Marshal(out)
		if e != nil || len(data) > 500<<10 || len(out.SourceGroups) > 16 || len(out.AssetIDs) > 256 {
			return ErrInvalid
		}
		return nil
	})
	if err != nil {
		return contracts.ExtractionContext{}, err
	}
	return
}
func extractionWindow(c contracts.ExtractionContext) (collab.MessageWindow, error) {
	if len(c.Window) == 0 || len(c.Window) > 384<<10 {
		return collab.MessageWindow{}, ErrInvalid
	}
	var w collab.MessageWindow
	e := json.Unmarshal([]byte(c.Window), &w)
	if e != nil || w.OrganizationID != c.OrganizationID || w.GroupID != c.GroupID || w.InitiatorID != c.InitiatorID {
		return collab.MessageWindow{}, ErrInvalid
	}
	return w, nil
}
func extractionExtraSources(c contracts.ExtractionContext) []Source {
	out := []Source{}
	for _, v := range c.AdditionalSources {
		p := Source{GroupID: v.GroupID, MessageIDs: slices.Clone(v.MessageIDs)}
		for _, r := range v.References {
			p.References = append(p.References, Reference{Kind: r.Kind, ID: r.ID, Revision: r.Revision})
		}
		out = append(out, p)
	}
	return out
}
func (s *Service) CheckExtraction(ctx context.Context, c contracts.ExtractionContext, actor string) error {
	return s.work.Within(ctx, func(tx Transaction) error {
		if _, e := tx.Memberships.Membership(ctx, organization.MembershipRequest{OrganizationID: c.OrganizationID, UserID: actor}); e != nil {
			return ErrForbidden
		}
		w, e := extractionWindow(c)
		if e != nil {
			return e
		}
		if e = tx.Windows.CheckWindow(ctx, w, actor); e != nil {
			return ErrForbidden
		}
		if _, _, e = checkSources(ctx, tx, c.OrganizationID, actor, extractionExtraSources(c)); len(c.AdditionalSources) > 0 && e != nil {
			return ErrForbidden
		}
		if e = tx.Sources.CheckGroups(ctx, collab.AccessRequest{OrganizationID: c.OrganizationID, ActorID: actor, GroupIDs: c.SourceGroups}); e != nil {
			return ErrForbidden
		}
		record, e := tx.Store.Extraction(ctx, c.OrganizationID, c.ExtractionID)
		if e != nil {
			return e
		}
		v := record.Snapshot()
		if v.GroupID != c.GroupID || v.AgentID != c.AgentID || v.InitiatorID != c.InitiatorID || v.After != w.After || v.Through != w.Through || len(v.MessageIDs) != len(w.Messages) {
			return ErrInvalid
		}
		for i, m := range w.Messages {
			if m.ID != v.MessageIDs[i] {
				return ErrInvalid
			}
		}
		return nil
	})
}
func (s *Service) LinkExtraction(ctx context.Context, c contracts.ExtractionContext, run string) error {
	return s.work.Within(ctx, func(tx Transaction) error {
		v, e := tx.Store.Extraction(ctx, c.OrganizationID, c.ExtractionID)
		if e != nil {
			return e
		}
		state := v.Snapshot()
		if state.InitiatorID != c.InitiatorID || state.AgentID != c.AgentID || state.GroupID != c.GroupID {
			return ErrForbidden
		}
		if e = v.LinkRun(state.Version, run); e != nil {
			return e
		}
		return tx.Store.SaveExtraction(ctx, v, state.Version)
	})
}
func (s *Service) Extractions(ctx context.Context, q Query) (out []ExtractionView, err error) {
	if q.Offset < 0 || q.Limit < 0 || q.Limit > 100 || len(q.Search) > 200 {
		return nil, ErrInvalid
	}
	if q.Limit == 0 {
		q.Limit = 50
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, q.OrganizationID, q.ActorID, false); e != nil {
			return e
		}
		groups, e := tx.Sources.ReadableGroups(ctx, q.OrganizationID, q.ActorID)
		if e != nil {
			return ErrForbidden
		}
		q.ReadableGroups = groups
		rows, e := tx.Store.Extractions(ctx, q)
		if e != nil {
			return e
		}
		out = make([]ExtractionView, 0, len(rows))
		for _, v := range rows {
			out = append(out, extractionView(v))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return
}
func (s *Service) Extraction(ctx context.Context, q Query) (out ExtractionView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, q.OrganizationID, q.ActorID, false); e != nil {
			return e
		}
		record, e := tx.Store.Extraction(ctx, q.OrganizationID, q.ID)
		if e != nil {
			return e
		}
		v := record.Snapshot()
		if e = tx.Sources.CheckGroups(ctx, collab.AccessRequest{OrganizationID: q.OrganizationID, ActorID: q.ActorID, GroupIDs: []string{v.GroupID}}); e != nil {
			return ErrNotFound
		}
		out = extractionView(record)
		return nil
	})
	if err != nil {
		return ExtractionView{}, err
	}
	return
}

type extractedCandidate struct {
	Domain, Change, Reason, SkillInstruction string
	Content                                  Content
	MessageIDs                               []string
}

func extractionCandidates(raw, status string) ([]extractedCandidate, string) {
	if status != "succeeded" || len(raw) == 0 || len(raw) > 512<<10 {
		return nil, "model did not return a structured conclusion"
	}
	decoded := new(struct {
		Candidates []struct {
			Domain           string `json:"domain"`
			Change           string `json:"change"`
			Reason           string `json:"reason"`
			SkillInstruction string `json:"skill_instruction"`
			Content          struct {
				Conclusion string   `json:"conclusion"`
				Evidence   string   `json:"evidence"`
				Scope      string   `json:"scope"`
				Example    string   `json:"example"`
				Questions  []string `json:"questions"`
				Fragments  []struct {
					ID               string   `json:"id"`
					Title            string   `json:"title"`
					Text             string   `json:"text"`
					SourceMessageIDs []string `json:"source_message_ids"`
				} `json:"fragments"`
			} `json:"content"`
			MessageIDs []string `json:"message_ids"`
		} `json:"candidates"`
	})
	// Model output keys are snake_case; every field needs an explicit tag so candidates are never silently dropped.
	// 模型输出键为 snake_case，每个字段都必须有显式 tag，候选才不会被静默丢弃。
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if e := decoder.Decode(decoded); e != nil || len(decoded.Candidates) > 10 {
		return nil, "model returned malformed JSON"
	}
	if e := decoder.Decode(new(any)); e != io.EOF {
		return nil, "model returned malformed JSON"
	}
	out := make([]extractedCandidate, 0, len(decoded.Candidates))
	for _, v := range decoded.Candidates {
		if v.Domain != "" && len(v.Domain) > 100 || v.Reason != "" && len(v.Reason) > 8000 || (v.SkillInstruction != "" && len(v.SkillInstruction) > 16000) {
			return nil, "model exceeded candidate bounds"
		}
		content := Content{Conclusion: v.Content.Conclusion, Evidence: v.Content.Evidence, Scope: v.Content.Scope, Example: v.Content.Example, Questions: v.Content.Questions}
		for _, fragment := range v.Content.Fragments {
			content.Fragments = append(content.Fragments, Fragment{ID: fragment.ID, Title: fragment.Title, Text: fragment.Text, SourceMessageIDs: fragment.SourceMessageIDs})
		}
		out = append(out, extractedCandidate{Domain: v.Domain, Change: v.Change, Reason: v.Reason, SkillInstruction: v.SkillInstruction, Content: content, MessageIDs: v.MessageIDs})
	}
	return out, ""
}

// CompleteExtraction registers model candidates in the caller's commit transaction; nothing is applied without human review.
// CompleteExtraction 在调用者提交事务内登记模型候选；任何内容不经人工审核不会生效。
func (s *Service) CompleteExtraction(ctx context.Context, c contracts.ExtractionContext, run, status, reason, output string) (out contracts.ExtractionOutcome, err error) {
	out = contracts.ExtractionOutcome{Status: status, Reason: reason}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, c.OrganizationID, c.InitiatorID, true); e != nil {
			return e
		}
		record, e := tx.Store.Extraction(ctx, c.OrganizationID, c.ExtractionID)
		if e != nil {
			return e
		}
		state := record.Snapshot()
		if state.Status != "queued" || state.RunID != run {
			return ErrConflict
		}
		candidates, failure := extractionCandidates(output, status)
		if failure != "" && status == "succeeded" {
			status, reason = "failed", failure
		}
		accepted := []string{}
		if status == "succeeded" {
			w, e := extractionWindow(c)
			if e != nil {
				return e
			}
			allowed := map[string]bool{}
			for _, m := range w.Messages {
				allowed[m.ID] = true
			}
			if e = tx.Windows.CheckWindow(ctx, w, c.InitiatorID); e != nil {
				return ErrForbidden
			}
			for _, v := range candidates {
				source := Source{GroupID: c.GroupID}
				for _, id := range v.MessageIDs {
					if !allowed[id] {
						return ErrForbidden
					}
					source.MessageIDs = append(source.MessageIDs, id)
				}
				if len(source.MessageIDs) == 0 {
					continue
				}
				for _, fragment := range v.Content.Fragments {
					for _, id := range fragment.SourceMessageIDs {
						if !slices.Contains(source.MessageIDs, id) {
							return ErrForbidden
						}
					}
				}
				for _, m := range w.Messages {
					if !slices.Contains(source.MessageIDs, m.ID) {
						continue
					}
					for _, r := range m.Source.DocumentReferences {
						source.References = append(source.References, Reference{Kind: "document", ID: r.ID, Revision: r.Revision})
					}
				}
				base := domain.BaseState{}
				domainID := ""
				// Only exact pinned names/aliases assign a domain; fuzzy search is not evidence.
				// 仅固定目录的精确名称或别名可分配领域，模糊搜索不构成匹配依据。
				name := strings.TrimSpace(v.Domain)
				for _, known := range c.Domains {
					matched := name == known.ID || strings.EqualFold(name, known.Name)
					for _, alias := range known.Aliases {
						matched = matched || strings.EqualFold(name, alias)
					}
					if name != "" && matched {
						current, e := tx.Store.Domain(ctx, c.OrganizationID, known.ID)
						if e != nil {
							return e
						}
						if current.Match(name) || name == known.ID {
							domainID = known.ID
							base.Domain = known.Version
						}
						break
					}
				}
				id, e := cryptoutil.NewID()
				if e != nil {
					return e
				}
				sources := []Source{source}
				for _, extra := range c.AdditionalSources {
					s := Source{GroupID: extra.GroupID, MessageIDs: append([]string(nil), extra.MessageIDs...)}
					for _, ref := range extra.References {
						s.References = append(s.References, Reference{Kind: ref.Kind, ID: ref.ID, Revision: ref.Revision})
					}
					sources = append(sources, s)
				}
				groups, assets, e := checkSources(ctx, tx, c.OrganizationID, c.InitiatorID, sources)
				if e != nil {
					return e
				}
				groups = append(groups, c.SourceGroups...)
				slices.Sort(groups)
				groups = slices.Compact(groups)
				change := v.Change
				if change == "new" || change == "supplement" || change == "duplicate" {
					matched, found, e := duplicateBase(ctx, tx, c.OrganizationID, c.InitiatorID, domainID, contentState(v.Content))
					if e != nil {
						return e
					}
					if found {
						matched.Domain = base.Domain
						base = matched
						change = "duplicate"
					}
				}
				candidate, e := domain.NewCandidate(domain.CandidateState{ID: id, OrganizationID: c.OrganizationID, DomainID: domainID, InitiatorID: c.InitiatorID, Change: change, Reason: v.Reason, SkillInstruction: v.SkillInstruction, Content: contentState(v.Content), Sources: sourceStates(sources), Base: base})
				if e != nil {
					// Rejected model candidates leave an audit trail instead of disappearing silently.
					// 被拒绝的模型候选留下审计痕迹，不再静默消失。
					if e = tx.Audit.Record(ctx, AuditRecord{c.OrganizationID, c.InitiatorID, "knowledge.candidate.dropped", state.ID}); e != nil {
						return e
					}
					continue
				}
				for _, asset := range media.IDs(domain.RenderContent(candidate.Snapshot().Content)) {
					if !slices.Contains(assets, asset) {
						return ErrForbidden
					}
				}
				if e = tx.Store.SaveCandidate(ctx, candidate, 0); e != nil {
					return e
				}
				if e = tx.Store.AppendSources(ctx, c.OrganizationID, "candidate", id, "extraction", sources, groups); e != nil {
					return e
				}
				if e = tx.References.Replace(ctx, media.ReferenceSet{OrganizationID: c.OrganizationID, ActorID: c.InitiatorID, Kind: "knowledge-candidate", ConsumerID: id, Slot: "sources", AssetIDs: assets}); e != nil {
					return e
				}
				if e = automaticCandidate(ctx, tx, c, w, candidate); e != nil {
					return e
				}
				accepted = append(accepted, id)
			}
			if len(accepted) == 0 && len(candidates) > 0 {
				status, reason = "failed", "model returned no attributable candidates"
			}
		}
		if e = record.Finish(state.Version, status, reason, accepted, time.Now().UTC()); e != nil {
			return e
		}
		if e = tx.Store.SaveExtraction(ctx, record, state.Version); e != nil {
			return e
		}
		// A failed window stays un-consumed so the next extraction retries the same messages.
		// 失败窗口不消耗游标，下次提炼重试同批消息。
		if status == "succeeded" {
			if e = tx.Store.AdvanceExtractionCursor(ctx, c.OrganizationID, c.GroupID, state.Through); e != nil {
				return e
			}
		}
		out = contracts.ExtractionOutcome{Status: status, Reason: reason, CandidateIDs: accepted}
		return tx.Audit.Record(ctx, AuditRecord{c.OrganizationID, c.InitiatorID, "knowledge.extraction." + status, state.ID})
	})
	if err != nil {
		return contracts.ExtractionOutcome{}, err
	}
	return
}
