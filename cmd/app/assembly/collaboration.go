package assembly

import (
	"context"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
	collabinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/infrastructure"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	mediacontracts "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/audit"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
	"gorm.io/gorm"
)

type CollaborationWork struct {
	db        *gorm.DB
	telemetry *observability.Runtime
	capacity  int64
}

func NewCollaborationWork(db *gorm.DB, telemetry *observability.Runtime, capacity ...int64) *CollaborationWork {
	n := int64(20)
	if len(capacity) > 0 {
		n = capacity[0]
	}
	return &CollaborationWork{db: db, telemetry: telemetry, capacity: n}
}
func (w *CollaborationWork) Within(ctx context.Context, fn func(collaboration.Transaction) error) error {
	return w.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(w.ports(tx)) })
}
func (w *CollaborationWork) ports(tx *gorm.DB) collaboration.Transaction {
	p := w.basePorts(tx)
	if w.capacity > 0 {
		p.Queue = collaborationReplyQueue{tx, w.telemetry, w.capacity}
	}
	return p
}
func (w *CollaborationWork) basePorts(tx *gorm.DB) collaboration.Transaction {
	cw := NewContentWork(tx, w.telemetry).ports(tx)
	mw := NewMediaWork(tx, w.telemetry).ports(tx)
	return collaboration.Transaction{Documents: content.New(boundContentWork{cw}, nil), Assets: collaborationAssetReader{mw}, References: mediaReferences{mw}, Store: collabinfra.NewStore(tx), Memberships: membershipReader{NewOrganizationWork(tx, w.telemetry).ports(tx)}, Agents: executionRuntimeReader{NewAgentWork(tx, w.telemetry).ports(tx)}, Audit: collaborationAudit{audit.NewStore(tx)}}
}

type collaborationAssetReader struct{ ports media.Transaction }

func (p collaborationAssetReader) ReadAsset(ctx context.Context, r mediacontracts.AssetRequest) (mediacontracts.Asset, error) {
	return media.ReadMetadata(ctx, p.ports, r)
}

type collaborationAudit struct{ store *audit.Store }

func (a collaborationAudit) Record(ctx context.Context, in collaboration.AuditRecord) error {
	return a.store.Append(ctx, audit.Entry{OrganizationID: in.OrganizationID, ActorID: in.ActorID, Action: in.Action, TargetID: in.TargetID})
}
