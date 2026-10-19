package assembly

import (
	"context"
	execution "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/application"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/contracts"
	infra "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/infrastructure"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/audit"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
	"gorm.io/gorm"
)

// executionExtractionQueue shares queue serialization, capacity and fencing with tasks and replies.
// executionExtractionQueue 与任务及回复共享队列串行化、容量与 fence。
type executionExtractionQueue struct {
	db        *gorm.DB
	telemetry *observability.Runtime
	capacity  int64
}

func (p executionExtractionQueue) LockExtractions(ctx context.Context) error {
	return infra.NewStore(p.db).LockQueue(ctx)
}
func (p executionExtractionQueue) EnqueueExtraction(ctx context.Context, c contracts.ExtractionRequest) (string, error) {
	ports := NewCollaborationWork(p.db, p.telemetry).basePorts(p.db)
	mw := NewMediaWork(p.db, p.telemetry).ports(p.db)
	tx := execution.Transaction{Skills: knowledgeRuntime{p.db, p.telemetry}, Extractions: knowledgeExtractions{p.db, p.telemetry}, Store: infra.NewStore(p.db), Memberships: ports.Memberships, Agents: ports.Agents, Replies: collaborationReplies{ports}, AssetReferences: mediaReferences{mw}, Audit: executionAudit{audit.NewStore(p.db)}}
	return execution.EnqueueExtraction(ctx, tx, c, p.capacity)
}
