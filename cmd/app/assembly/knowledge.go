package assembly

import (
	"context"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	knowledge "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/application"
	knowledgeinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/infrastructure"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/audit"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
	"gorm.io/gorm"
)

type KnowledgeWork struct {
	db        *gorm.DB
	telemetry *observability.Runtime
	capacity  int64
}

func NewKnowledgeWork(db *gorm.DB, telemetry *observability.Runtime, capacity ...int64) *KnowledgeWork {
	queue := int64(0)
	for _, v := range capacity {
		queue = v
	}
	return &KnowledgeWork{db, telemetry, queue}
}
func (w *KnowledgeWork) Within(ctx context.Context, fn func(knowledge.Transaction) error) error {
	return w.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(w.ports(tx)) })
}
func (w *KnowledgeWork) ports(tx *gorm.DB) knowledge.Transaction {
	cw := NewContentWork(tx, w.telemetry).ports(tx)
	mw := NewMediaWork(tx, w.telemetry).ports(tx)
	return knowledge.Transaction{Store: knowledgeinfra.NewStore(tx), Memberships: membershipReader{NewOrganizationWork(tx, w.telemetry).ports(tx)}, Sources: sourceAccess(tx, w.telemetry), Agents: executionRuntimeReader{NewAgentWork(tx, w.telemetry).ports(tx)}, Windows: collaborationWindows{NewCollaborationWork(tx, w.telemetry, 0).basePorts(tx)}, Documents: content.New(boundContentWork{cw}, nil), Messages: collaborationMessageSources{NewCollaborationWork(tx, w.telemetry, 0).basePorts(tx)}, Queue: executionExtractionQueue{db: tx, telemetry: w.telemetry, capacity: w.capacity}, References: mediaReferences{mw}, Audit: knowledgeAudit{audit.NewStore(tx)}}
}

type knowledgeAudit struct{ store *audit.Store }

func (a knowledgeAudit) Record(ctx context.Context, r knowledge.AuditRecord) error {
	return a.store.Append(ctx, audit.Entry{OrganizationID: r.OrganizationID, ActorID: r.ActorID, Action: r.Action, TargetID: r.TargetID})
}
