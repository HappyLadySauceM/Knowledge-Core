// Package assembly binds context-owned adapters to explicit database transactions.
// Package assembly 将各上下文适配器绑定到显式数据库事务。
package assembly

import (
	"context"
	"errors"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	contentinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/content/infrastructure"
	orgcontracts "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/database"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"

	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	identityinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/infrastructure"
	notificationinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/infrastructure"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	organizationinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/infrastructure"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/audit"
	"gorm.io/gorm"
)

type IdentityWork struct {
	db        *gorm.DB
	telemetry *observability.Runtime
}

func NewIdentityWork(db *gorm.DB, telemetry *observability.Runtime) *IdentityWork {
	return &IdentityWork{db: db, telemetry: telemetry}
}

// Within commits all repositories and queued emails together, or rolls them back.
// Within 一次提交所有仓储与邮件入队操作，失败则全部回滚。
func (w *IdentityWork) Within(ctx context.Context, fn func(identity.Transaction) error) error {
	if w == nil || w.db == nil || ctx == nil || fn == nil {
		return errors.New("invalid identity transaction")
	}
	return w.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		store := identityinfra.NewStore(tx, nil)
		return fn(identity.Transaction{InitialOrganization: initialOrganization{NewOrganizationWork(tx, w.telemetry).ports(tx)}, Accounts: store, Sessions: store, Tokens: store, Emails: bindQueue(notificationinfra.NewStore(tx), w.telemetry), Audit: identityAudit{audit.NewStore(tx)}})
	})
}

type identityAudit struct{ store *audit.Store }

func (a identityAudit) Record(ctx context.Context, v identity.AuditRecord) error {
	// Identity actions are organization-independent; audit rows persist with a NULL organization.
	// 身份动作与组织无关；审计行以 NULL 组织持久化。
	return a.store.Append(ctx, audit.Entry{ActorID: v.ActorID, Action: v.Action, TargetID: v.TargetID})
}

type OrganizationWork struct {
	db        *gorm.DB
	telemetry *observability.Runtime
}

func NewOrganizationWork(db *gorm.DB, telemetry *observability.Runtime) *OrganizationWork {
	return &OrganizationWork{db: db, telemetry: telemetry}
}
func (w *OrganizationWork) ports(tx *gorm.DB) organization.Transaction {
	store := organizationinfra.NewStore(tx)
	return organization.Transaction{Eligibility: identityinfra.NewStore(tx, nil), Organizations: store, Memberships: store, Departments: store, Invitations: store, Queries: store, Audit: organizationAudit{audit.NewStore(tx)}, Emails: bindQueue(notificationinfra.NewStore(tx), w.telemetry)}
}

type organizationAudit struct{ store *audit.Store }

func (a organizationAudit) Record(ctx context.Context, v organization.AuditRecord) error {
	return a.store.Append(ctx, audit.Entry{OrganizationID: v.OrganizationID, ActorID: v.ActorID, Action: v.Action, TargetID: v.TargetID})
}
func (w *OrganizationWork) Within(ctx context.Context, fn func(organization.Transaction) error) error {
	if w == nil || w.db == nil || ctx == nil || fn == nil {
		return errors.New("invalid organization transaction")
	}
	return w.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(w.ports(tx)) })
}

// Read provides one read-only repeatable snapshot for authorization, totals and rows.
// Read 为权限、总数与列表提供同一个只读可重复快照。
func (w *OrganizationWork) Read(ctx context.Context, fn func(organization.Transaction) error) error {
	if w == nil || w.db == nil || ctx == nil || fn == nil {
		return errors.New("invalid organization snapshot")
	}
	options := database.SnapshotOptions(w.db.Dialector)
	return w.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(w.ports(tx)) }, options)
}

type initialOrganization struct{ ports organization.Transaction }

func (p initialOrganization) Initialize(ctx context.Context, in orgcontracts.InitializationCommand) (orgcontracts.InitialOrganization, error) {
	return organization.InitializeOrganization(ctx, in, p.ports)
}

type membershipReader struct{ ports organization.Transaction }

func (p membershipReader) Membership(ctx context.Context, in orgcontracts.MembershipRequest) (orgcontracts.MembershipInfo, error) {
	return organization.ReadMembership(ctx, in, p.ports)
}

type ContentWork struct {
	db        *gorm.DB
	telemetry *observability.Runtime
}

func NewContentWork(db *gorm.DB, telemetry *observability.Runtime) *ContentWork {
	return &ContentWork{db: db, telemetry: telemetry}
}
func (w *ContentWork) ports(tx *gorm.DB) content.Transaction {
	return content.Transaction{Sources: sourceAccess(tx, w.telemetry), Media: mediaReferences{NewMediaWork(tx, w.telemetry).ports(tx)}, Audit: contentAudit{audit.NewStore(tx)}, Articles: contentinfra.NewStore(tx), Memberships: membershipReader{NewOrganizationWork(tx, w.telemetry).ports(tx)}}
}
func (w *ContentWork) Within(ctx context.Context, fn func(content.Transaction) error) error {
	return w.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(w.ports(tx)) })
}

type contentAudit struct{ store *audit.Store }

func (a contentAudit) Record(ctx context.Context, record content.AuditRecord) error {
	return a.store.Append(ctx, audit.Entry{OrganizationID: record.OrganizationID, ActorID: record.ActorID, Action: record.Action, TargetID: record.TargetID})
}
