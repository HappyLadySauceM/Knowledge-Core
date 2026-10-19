package assembly

import (
	"context"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/agent/infrastructure"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/audit"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
	"gorm.io/gorm"
)

type AgentWork struct {
	db        *gorm.DB
	telemetry *observability.Runtime
}

func NewAgentWork(db *gorm.DB, telemetry *observability.Runtime) *AgentWork {
	return &AgentWork{db, telemetry}
}
func (w *AgentWork) ports(tx *gorm.DB) agent.Transaction {
	return agent.Transaction{Skills: knowledgeRuntime{tx, w.telemetry}, Store: infrastructure.NewStore(tx), Memberships: membershipReader{NewOrganizationWork(tx, w.telemetry).ports(tx)}, Audit: agentAudit{audit.NewStore(tx)}}
}
func (w *AgentWork) Within(ctx context.Context, fn func(agent.Transaction) error) error {
	return w.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(w.ports(tx)) })
}

type agentAudit struct{ store *audit.Store }

func (a agentAudit) Record(ctx context.Context, org, actor, action, target string) error {
	return a.store.Append(ctx, audit.Entry{OrganizationID: org, ActorID: actor, Action: action, TargetID: target})
}
