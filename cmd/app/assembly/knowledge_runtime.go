package assembly

import (
	"context"
	knowledge "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/application"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
	"gorm.io/gorm"
)

type boundKnowledgeWork struct{ ports knowledge.Transaction }

func (w boundKnowledgeWork) Within(ctx context.Context, fn func(knowledge.Transaction) error) error {
	return fn(w.ports)
}

// knowledgeRuntime binds lazily to the caller's transaction, without recursive context construction.
// knowledgeRuntime 延迟绑定调用者事务，避免上下文构造递归。
type knowledgeRuntime struct {
	db        *gorm.DB
	telemetry *observability.Runtime
}

func (r knowledgeRuntime) VisibleSkills(ctx context.Context, in contracts.SkillRequest) ([]string, error) {
	return knowledge.New(boundKnowledgeWork{NewKnowledgeWork(r.db, r.telemetry).ports(r.db)}).VisibleSkills(ctx, in)
}
func (r knowledgeRuntime) CaptureSkills(ctx context.Context, in contracts.SkillRequest) (contracts.SkillContext, error) {
	return knowledge.New(boundKnowledgeWork{NewKnowledgeWork(r.db, r.telemetry).ports(r.db)}).CaptureSkills(ctx, in)
}
func (r knowledgeRuntime) CheckSkills(ctx context.Context, in contracts.SkillContext) error {
	return knowledge.New(boundKnowledgeWork{NewKnowledgeWork(r.db, r.telemetry).ports(r.db)}).CheckSkills(ctx, in)
}
