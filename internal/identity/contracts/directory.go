// Package contracts publishes identity queries without exposing domain state.
// Package contracts 发布身份查询契约，不暴露领域状态。
package contracts

import "context"

// AccountProfile is a copied account eligibility and display snapshot.
// AccountProfile 是复制的账号资格与展示快照。
type AccountProfile struct {
	ID, Email, DisplayName string
	Active, EmailVerified  bool
}

// AccountEligibility supplies authoritative qualification while the calling transaction holds the account lock.
// AccountEligibility 在调用方事务持有账号锁期间提供权威资格信息。
type AccountEligibility interface {
	EligibleAccount(context.Context, string) (AccountProfile, error)
}

// Directory supplies authoritative eligibility and bounded batch display queries.
// Directory 提供权威资格查询和有界批量展示查询。
type Directory interface {
	AccountProfile(context.Context, string) (AccountProfile, error)
	AccountProfiles(context.Context, []string) (map[string]AccountProfile, error)
}
