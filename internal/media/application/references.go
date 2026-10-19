package application

import "context"

// RemoveReferences is reserved for authorized consumer deletion in the same transaction.
// RemoveReferences 仅供已授权的消费方在同一事务内删除资源时使用。
func RemoveReferences(ctx context.Context, tx Transaction, org, kind, id string) error {
	if org == "" || kind == "" || id == "" {
		return ErrInvalid
	}
	if err := tx.Store.LockPool(ctx, org); err != nil {
		return err
	}
	return tx.Store.RemoveReferences(ctx, org, kind, id)
}
