package contracts

import "context"

type MembershipRequest struct{ OrganizationID, UserID string }
type MembershipInfo struct{ ID, Role string }

// MembershipReader returns an active membership snapshot inside the caller's transaction.
// MembershipReader 在调用者事务内返回活跃成员快照。
type MembershipReader interface {
	Membership(context.Context, MembershipRequest) (MembershipInfo, error)
}
