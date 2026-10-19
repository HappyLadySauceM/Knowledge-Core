package assembly

import (
	"context"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	agentcontracts "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/contracts"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	execution "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/application"
	infrastructure "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/infrastructure"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/audit"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
	"gorm.io/gorm"
)

type ExecutionWork struct {
	db        *gorm.DB
	telemetry *observability.Runtime
	blobs     media.BlobStore
	limits    media.Limits
}

func NewExecutionWork(db *gorm.DB, telemetry *observability.Runtime, blobs media.BlobStore, limits media.Limits) *ExecutionWork {
	return &ExecutionWork{db: db, telemetry: telemetry, blobs: blobs, limits: limits}
}
func (w *ExecutionWork) Within(ctx context.Context, fn func(execution.Transaction) error) error {
	return w.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		mw := NewMediaWork(tx, w.telemetry).ports(tx)
		assets, e := media.New(boundMediaWork{mw}, w.blobs, w.limits)
		if e != nil {
			return e
		}
		cw := NewContentWork(tx, w.telemetry).ports(tx)
		aw := NewAgentWork(tx, w.telemetry).ports(tx)
		return fn(execution.Transaction{Skills: knowledgeRuntime{tx, w.telemetry}, Extractions: knowledgeExtractions{tx, w.telemetry}, Store: infrastructure.NewStore(tx), Memberships: membershipReader{NewOrganizationWork(tx, w.telemetry).ports(tx)}, Agents: executionRuntimeReader{aw}, Replies: collaborationReplies{NewCollaborationWork(tx, w.telemetry).basePorts(tx)}, MessageSources: collaborationMessageSources{NewCollaborationWork(tx, w.telemetry).basePorts(tx)}, Documents: content.New(boundContentWork{cw}, nil), Assets: assets, AssetReferences: mediaReferences{mw}, Audit: executionAudit{audit.NewStore(tx)}})
	})
}

type boundMediaWork struct{ ports media.Transaction }

func (w boundMediaWork) Within(ctx context.Context, fn func(media.Transaction) error) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	return fn(w.ports)
}

type boundContentWork struct{ ports content.Transaction }

func (w boundContentWork) Within(ctx context.Context, fn func(content.Transaction) error) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	return fn(w.ports)
}

type boundAgentWork struct{ ports agent.Transaction }

func (w boundAgentWork) Within(ctx context.Context, fn func(agent.Transaction) error) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	return fn(w.ports)
}

type executionRuntimeReader struct{ ports agent.Transaction }

func (r executionRuntimeReader) CaptureRuntime(ctx context.Context, in agentcontracts.RuntimeRequest) (agentcontracts.RuntimeSnapshot, error) {
	return agent.New(boundAgentWork{r.ports}, nil, nil, nil).CaptureRuntime(ctx, in)
}
func (r executionRuntimeReader) CheckRuntime(ctx context.Context, in agentcontracts.RuntimeSnapshot) error {
	return agent.New(boundAgentWork{r.ports}, nil, nil, nil).CheckRuntime(ctx, in)
}

type executionAudit struct{ store *audit.Store }

func (a executionAudit) Record(ctx context.Context, org, actor, action, target string) error {
	return a.store.Append(ctx, audit.Entry{OrganizationID: org, ActorID: actor, Action: action, TargetID: target})
}
