package application

import (
	"context"
	"fmt"
	"unicode/utf8"

	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/domain"
)

type extractionWork struct{ transaction Transaction }

func (w extractionWork) Within(ctx context.Context, action func(Transaction) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return action(w.transaction)
}

// automaticCandidate applies only a provable first, verbatim statement under explicit policy and existing human authority.
// automaticCandidate 仅在明确策略及既有人类权限下自动应用可证明的首条原话；任何推断、旧知识或不确定性均留待人工审核。
func automaticCandidate(ctx context.Context, tx Transaction, captured contracts.ExtractionContext, window collaboration.MessageWindow, candidate domain.Candidate) error {
	state := candidate.Snapshot()
	if state.DomainID == "" || state.Change != "new" || len(window.Messages) != 1 || len(captured.AdditionalSources) != 0 || len(state.Sources) != 1 || len(state.Sources[0].MessageIDs) != 1 || state.Sources[0].MessageIDs[0] != window.Messages[0].ID {
		return nil
	}
	d, err := tx.Store.Domain(ctx, state.OrganizationID, state.DomainID)
	if err != nil {
		return err
	}
	setting := d.Snapshot()
	if setting.Policy == "review" || setting.Archived || setting.Version != state.Base.Domain {
		return nil
	}
	role, err := begin(ctx, tx, state.OrganizationID, state.InitiatorID, true)
	if err != nil {
		return err
	}
	if !d.CanMaintain(state.InitiatorID, role) {
		return nil
	}
	exists, err := tx.Store.DomainHasKnowledge(ctx, state.OrganizationID, state.DomainID)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	body := window.Messages[0].Body
	content := state.Content
	// Canonical verbatim fields prove no new model-authored claim or instruction is being accepted.
	// 规范原话字段证明没有接受模型新编写的断言或指令；不采信模型自报“无矛盾”。
	safe := content.Conclusion == body && content.Evidence == body && content.Example == body && content.Scope == setting.Name && len(content.Fragments) == 0 && len(content.Questions) == 0
	if !safe || setting.Policy == "automatic" && state.SkillInstruction != "" {
		return nil
	}
	mode := candidate.AutomaticMode(d, domain.AutomaticChecks{ExactDomain: true, BasesCurrent: true, EvidenceVerified: true, SourcesCompatible: true, SafetyVerified: safe, DocumentUnchanged: true})
	if mode == "review" {
		return nil
	}
	if mode == "automatic" {
		// Mirror the skill instruction built during approval; an oversized verbatim
		// message degrades to manual review instead of failing the whole extraction.
		// 与审批时构造的 Skill 指令保持一致；超长原话消息降级为人工审核，不让整个提炼失败。
		instruction := state.SkillInstruction
		if instruction == "" {
			instruction = fmt.Sprintf("适用：%s\n\n步骤：\n1. 读取获授权的固定版本知识。\n2. %s\n3. 核对证据、版本及当前权限。\n\n边界：不扩大目标或动作，不自动发布。", state.Content.Scope, state.Content.Conclusion)
		}
		if !utf8.ValidString(instruction) || utf8.RuneCountInString(instruction) > 16000 {
			return nil
		}
	}
	service := New(extractionWork{transaction: tx})
	if _, err = service.Approve(ctx, ReviewCommand{OrganizationID: state.OrganizationID, ActorID: state.InitiatorID, ID: state.ID, ExpectedVersion: state.Version, WithSkill: mode == "automatic"}); err != nil {
		return err
	}
	return tx.Audit.Record(ctx, AuditRecord{state.OrganizationID, state.InitiatorID, "knowledge.candidate.automatic." + mode, state.ID})
}
