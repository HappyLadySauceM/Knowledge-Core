package infrastructure

import (
	"context"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/notification/application"
	"gorm.io/gorm"
)

// DeliveryWork binds delivery repositories explicitly to the notification transaction.
// DeliveryWork 将投递仓储显式绑定到通知事务。
type DeliveryWork struct{ db *gorm.DB }

func NewDeliveryWork(db *gorm.DB) *DeliveryWork { return &DeliveryWork{db: db} }
func (w *DeliveryWork) Within(ctx context.Context, fn func(application.Transaction) error) error {
	if w == nil || w.db == nil || ctx == nil || fn == nil {
		return application.ErrInvalidConfiguration
	}
	return storeError("notification transaction", w.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(application.Transaction{Deliveries: &Store{db: tx, bound: true}}) }))
}

// within avoids nested transactions when an explicit notification work unit supplied the connection.
// within 在显式通知工作单元已提供连接时避免嵌套事务。
func (s *Store) within(ctx context.Context, fn func(*gorm.DB) error) error {
	if s.bound {
		return fn(s.db.WithContext(ctx))
	}
	return s.db.WithContext(ctx).Transaction(fn)
}
