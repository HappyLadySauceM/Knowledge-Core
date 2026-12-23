package assembly

import (
	"context"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	contentcontracts "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	contentinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/content/infrastructure"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	infrastructure "github.com/HappyLadySauceM/Knowledge-Core/internal/media/infrastructure"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/audit"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
	"gorm.io/gorm"
)

type MediaWork struct {
	db        *gorm.DB
	telemetry *observability.Runtime
}

func NewMediaWork(db *gorm.DB, telemetry *observability.Runtime) *MediaWork {
	return &MediaWork{db, telemetry}
}
func (w *MediaWork) ports(tx *gorm.DB) media.Transaction {
	return media.Transaction{Store: infrastructure.NewStore(tx), Memberships: membershipReader{NewOrganizationWork(tx, w.telemetry).ports(tx)}, Audit: mediaAudit{audit.NewStore(tx)}, Content: contentReferenceReader{content.Transaction{Articles: contentinfra.NewStore(tx), Memberships: membershipReader{NewOrganizationWork(tx, w.telemetry).ports(tx)}}}}
}
func (w *MediaWork) Within(ctx context.Context, fn func(media.Transaction) error) error {
	return w.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(w.ports(tx)) })
}

type mediaAudit struct{ store *audit.Store }

func (a mediaAudit) Record(ctx context.Context, org, actor, action, target string) error {
	return a.store.Append(ctx, audit.Entry{OrganizationID: org, ActorID: actor, Action: action, TargetID: target})
}

type contentReferenceReader struct{ ports content.Transaction }

func (p contentReferenceReader) ReadReference(ctx context.Context, in contentcontracts.ReferenceRequest) (contentcontracts.ReferenceInfo, error) {
	return content.ReadReference(ctx, p.ports, in)
}

type mediaReferences struct{ ports media.Transaction }

func (p mediaReferences) SourceGroups(ctx context.Context, org, actor string, ids []string) ([]string, error) {
	return media.SourceGroups(ctx, p.ports, actor, org, ids)
}
func (p mediaReferences) Replace(ctx context.Context, set contracts.ReferenceSet) error {
	return media.ReplaceReferences(ctx, p.ports, set)
}
func (p mediaReferences) Remove(ctx context.Context, org, kind, id string) error {
	return media.RemoveReferences(ctx, p.ports, org, kind, id)
}
