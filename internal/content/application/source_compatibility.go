package application

import (
	"context"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
)

// RestrictedReaders returns a proven bounded audience, not an administrator's assumed audience.
// RestrictedReaders 返回经过证明的有界实际读者集合，不以管理员身份推定读者范围。
func (s *Service) RestrictedReaders(ctx context.Context, r contracts.DocumentRequest) (out []string, err error) {
	defer func() {
		err = documentError(err)
		if err != nil {
			out = nil
		}
	}()
	err = s.work.Within(ctx, func(tx Transaction) error {
		a, e := loadAuthorized(ctx, tx, r.OrganizationID, r.ID, r.ActorID, "read")
		if e != nil {
			return e
		}
		old, e := tx.Articles.SourceGroups(ctx, r.OrganizationID, r.ID, "draft")
		if e != nil {
			return e
		}
		// Unrestricted or uncertain audiences remain pending instead of being silently narrowed.
		// 无限制或无法确定的读者范围保持待审，不能静默收窄。
		if len(old) == 0 || tx.Sources == nil {
			return ErrForbidden
		}
		previous, e := tx.Sources.GroupReaders(ctx, collaboration.AccessRequest{OrganizationID: r.OrganizationID, ActorID: r.ActorID, GroupIDs: old})
		if e != nil {
			return ErrForbidden
		}
		for _, reader := range previous {
			member, e := tx.Memberships.Membership(ctx, organization.MembershipRequest{OrganizationID: r.OrganizationID, UserID: reader})
			if e != nil {
				return ErrForbidden
			}
			if a.CanAccess(reader, member.Role, "read") {
				out = append(out, reader)
			}
		}
		return nil
	})
	return
}
