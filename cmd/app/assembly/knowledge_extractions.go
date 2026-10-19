package assembly

import (
	"context"
	knowledge "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/application"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
	"gorm.io/gorm"
)

// knowledgeExtractions binds extraction candidate registration to the caller's transaction.
// knowledgeExtractions 将提炼候选登记绑定到调用者事务。
type knowledgeExtractions struct {
	db        *gorm.DB
	telemetry *observability.Runtime
}

func (r knowledgeExtractions) CaptureExtraction(ctx context.Context, in contracts.ExtractionRequest) (contracts.ExtractionContext, error) {
	return knowledge.New(boundKnowledgeWork{NewKnowledgeWork(r.db, r.telemetry).ports(r.db)}).CaptureExtraction(ctx, in)
}
func (r knowledgeExtractions) CheckExtraction(ctx context.Context, c contracts.ExtractionContext, actor string) error {
	return knowledge.New(boundKnowledgeWork{NewKnowledgeWork(r.db, r.telemetry).ports(r.db)}).CheckExtraction(ctx, c, actor)
}
func (r knowledgeExtractions) LinkExtraction(ctx context.Context, c contracts.ExtractionContext, run string) error {
	return knowledge.New(boundKnowledgeWork{NewKnowledgeWork(r.db, r.telemetry).ports(r.db)}).LinkExtraction(ctx, c, run)
}
func (r knowledgeExtractions) CompleteExtraction(ctx context.Context, c contracts.ExtractionContext, run, status, reason, output string) (contracts.ExtractionOutcome, error) {
	return knowledge.New(boundKnowledgeWork{NewKnowledgeWork(r.db, r.telemetry).ports(r.db)}).CompleteExtraction(ctx, c, run, status, reason, output)
}
