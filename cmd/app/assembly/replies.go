package assembly

import (
	"context"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
	collab "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	execution "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/application"
	queue "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/contracts"
	infra "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/infrastructure"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/audit"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
	"gorm.io/gorm"
)

type collaborationReplies struct{ ports collaboration.Transaction }

func (p collaborationReplies) CaptureReply(ctx context.Context, r collab.ReplyOrigin) (collab.ReplyContext, error) {
	return collaboration.CaptureReply(ctx, p.ports, r)
}
func (p collaborationReplies) CheckReply(ctx context.Context, r collab.ReplyContext, actor string) error {
	return collaboration.CheckReply(ctx, p.ports, r, actor)
}
func (p collaborationReplies) CommitReply(ctx context.Context, r collab.ReplyContext, id, body string) (string, error) {
	return collaboration.CommitReply(ctx, p.ports, r, id, body)
}

func (p collaborationReplies) CheckReplyControl(ctx context.Context, c collab.ReplyContext, actor string) error {
	return collaboration.CheckReplyControl(ctx, p.ports, c, actor)
}
func (p collaborationReplies) LinkReply(ctx context.Context, r collab.ReplyOrigin, id string) error {
	return collaboration.LinkReply(ctx, p.ports, r, id)
}

type collaborationMessageSources struct{ ports collaboration.Transaction }

func (p collaborationMessageSources) CaptureMessageSource(ctx context.Context, r collab.MessageSourceOrigin, actor string) (collab.MessageSource, error) {
	return collaboration.CaptureMessageSource(ctx, p.ports, r, actor)
}
func (p collaborationMessageSources) CheckMessageSource(ctx context.Context, r collab.MessageSource, actor string) error {
	return collaboration.CheckMessageSource(ctx, p.ports, r, actor)
}

type collaborationReplyQueue struct {
	db        *gorm.DB
	telemetry *observability.Runtime
	capacity  int64
}

func (p collaborationReplyQueue) LockReplies(ctx context.Context) error {
	return infra.NewStore(p.db).LockQueue(ctx)
}
func (p collaborationReplyQueue) EnqueueReply(ctx context.Context, r queue.ReplyRequest) (string, error) {
	ports := NewCollaborationWork(p.db, p.telemetry).basePorts(p.db)
	mw := NewMediaWork(p.db, p.telemetry).ports(p.db)
	tx := execution.Transaction{Skills: knowledgeRuntime{p.db, p.telemetry}, Store: infra.NewStore(p.db), Memberships: ports.Memberships, Agents: ports.Agents, Replies: collaborationReplies{ports}, AssetReferences: mediaReferences{mw}, Audit: executionAudit{audit.NewStore(p.db)}}
	return execution.EnqueueReply(ctx, tx, r, p.capacity)
}
