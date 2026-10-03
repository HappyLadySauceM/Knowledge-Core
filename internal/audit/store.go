package audit

import (
	"context"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/security/cryptoutil"
	"gorm.io/gorm"
)

type Entry struct{ OrganizationID, ActorID, Action, TargetID string }
type Store struct{ db *gorm.DB }
type row struct {
	ID                                  string `gorm:"primaryKey;type:uuid"`
	OrganizationID, ActorUserID         *string
	Action, TargetID, Result, RequestID string
	CreatedAt                           time.Time
}

func (row) TableName() string { return "audit_events" }

// NewStore binds audit writes to the caller's transaction.
// NewStore 将审计写入绑定到调用方事务。
func NewStore(db *gorm.DB) *Store { return &Store{db: db} }

// Append records a successful business fact without storing request or token bodies.
// Append 记录成功业务事实，不存储请求正文或令牌内容。
func (s *Store) Append(ctx context.Context, v Entry) error {
	id, e := cryptoutil.NewID()
	if e != nil {
		return e
	}
	return s.db.WithContext(ctx).Create(&row{ID: id, OrganizationID: &v.OrganizationID, ActorUserID: &v.ActorID, Action: v.Action, TargetID: v.TargetID, Result: "success", RequestID: RequestID(ctx), CreatedAt: time.Now().UTC()}).Error
}
