package assembly_test

import (
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	knowledge "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/application"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/contracts"
	"testing"
)

func TestBuiltinSkillsHaveImmutableVersionsAndShareBoundedPagination(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, owner := organizationOwner(t, f)
			service := knowledge.New(assembly.NewKnowledgeWork(f.db, nil))
			query := knowledge.Query{OrganizationID: org, ActorID: owner, Limit: 2}
			first, e := service.Skills(f.ctx, query)
			if e != nil || len(first) != 2 || !first[0].Builtin || !first[1].Builtin {
				t.Fatal(first, e)
			}
			custom, e := service.SaveSkill(f.ctx, knowledge.SkillCommand{OrganizationID: org, ActorID: owner, Name: "Custom instruction", Description: "Organization-owned instruction", Instruction: "Never expand explicit authority"})
			if e != nil {
				t.Fatal(e)
			}
			query.Offset = 2
			next, e := service.Skills(f.ctx, query)
			if e != nil || len(next) != 2 || !next[0].Builtin || next[1].ID != custom.ID {
				t.Fatal("registry/SQL boundary pagination", next, e)
			}
			query.Offset = 4
			last, e := service.Skills(f.ctx, query)
			if e != nil || len(last) != 0 {
				t.Fatal("pagination repeated a registry item", last, e)
			}
			query.Offset = 0
			query.Search = "素材整理"
			search, e := service.Skills(f.ctx, query)
			if e != nil || len(search) != 1 || search[0].Name != "素材整理" {
				t.Fatal("builtin search", search, e)
			}
			query.Search = ""
			query.Status = "disabled"
			disabled, e := service.Skills(f.ctx, query)
			if e != nil || len(disabled) != 0 {
				t.Fatal(disabled, e)
			}
			builtin, e := service.Skill(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: first[0].ID})
			if e != nil || builtin.Revision != 1 || builtin.Version != 1 || builtin.OrganizationID != "" {
				t.Fatal(builtin, e)
			}
			if _, e = service.SaveSkill(f.ctx, knowledge.SkillCommand{OrganizationID: org, ActorID: owner, ID: builtin.ID, Name: builtin.Name, Description: builtin.Description, Instruction: "forged write permission", ExpectedVersion: 1}); !errors.Is(e, knowledge.ErrForbidden) {
				t.Fatal("builtin edited", e)
			}
			if _, e = service.SetSkillStatus(f.ctx, knowledge.StatusCommand{OrganizationID: org, ActorID: owner, ID: builtin.ID, ExpectedVersion: 1, Status: "disabled"}); !errors.Is(e, knowledge.ErrForbidden) {
				t.Fatal("builtin disabled", e)
			}
			if _, e = service.RestoreSkill(f.ctx, knowledge.RestoreCommand{OrganizationID: org, ActorID: owner, ID: builtin.ID, ExpectedVersion: 1, Revision: 1}); !errors.Is(e, knowledge.ErrForbidden) {
				t.Fatal("builtin restored", e)
			}
			history, e := service.SkillVersions(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: builtin.ID})
			if e != nil || len(history) != 1 || history[0].Instruction != builtin.Instruction {
				t.Fatal("builtin history", history, e)
			}
			fixed, e := service.CaptureSkills(f.ctx, contracts.SkillRequest{OrganizationID: org, ActorID: owner, IDs: []string{builtin.ID}})
			if e != nil || len(fixed.Skills) != 1 || fixed.Skills[0].Instruction != builtin.Instruction || len(fixed.SourceGroups) != 0 || len(fixed.AssetIDs) != 0 {
				t.Fatal("builtin runtime pin", fixed, e)
			}
			if e = service.CheckSkills(f.ctx, fixed); e != nil {
				t.Fatal(e)
			}
			fixed.Skills[0].Instruction = "arbitrary tool authority"
			if e = service.CheckSkills(f.ctx, fixed); e == nil {
				t.Fatal("forged builtin snapshot accepted")
			}
			var count int64
			if e = f.db.Table("knowledge_skills").Where("organization_id = ?", org).Count(&count).Error; e != nil || count != 1 {
				t.Fatal("virtual registry persisted mutable rows", count, e)
			}
		})
	}
}
