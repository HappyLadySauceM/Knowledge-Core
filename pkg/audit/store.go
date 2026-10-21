package audit

import (
	"context"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"gorm.io/gorm"
)

// Entry contains the neutral identifiers of an authorized successful business action.
// Entry 包含已授权且成功的业务动作的中立标识。
type Entry struct{ OrganizationID, ActorID, Action, TargetID string }

// Store appends audit records using the transaction-bound database connection.
// Store 使用绑定事务的数据库连接追加审计记录。
type Store struct{ db *gorm.DB }
type row struct {
	ID                                  string `gorm:"primaryKey;type:uuid"`
	OrganizationID, ActorUserID         *string
	Action, TargetID, Result, RequestID string
	TraceID, SpanID                     string
	CreatedAt                           time.Time
}

func (row) TableName() string { return "audit_events" }

// NewStore binds audit writes to the caller's transaction.
// NewStore 将审计写入绑定到调用方事务。
func NewStore(db *gorm.DB) *Store { return &Store{db: db} }

// Append records a successful business fact without storing request or token bodies.
// Append 记录成功业务事实，不存储请求正文或令牌内容。
// An empty organization persists as NULL for organization-independent actions such as identity.
// 空组织在身份等与组织无关的动作中持久化为 NULL。
func (s *Store) Append(ctx context.Context, v Entry) error {
	id, err := cryptoutil.NewID()
	if err != nil {
		return err
	}
	traceID, spanID := observability.IDs(ctx)
	var organization *string
	if v.OrganizationID != "" {
		organization = &v.OrganizationID
	}
	return s.db.WithContext(ctx).Create(&row{ID: id, OrganizationID: organization, ActorUserID: &v.ActorID, Action: v.Action, TargetID: v.TargetID, Result: "success", RequestID: observability.RequestID(ctx), TraceID: traceID, SpanID: spanID, CreatedAt: time.Now().UTC()}).Error
}
