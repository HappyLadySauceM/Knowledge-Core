package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"time"
)

type InitializeCommand struct{ Email, Password, DisplayName, OrganizationName string }
type InitializationResult struct{ UserID, OrganizationID string }

// InitializeOwner provisions a fresh deployment; hashing happens before the atomic account/organization transaction.
// InitializeOwner 初始化全新部署；密码计算在账号与组织的原子事务之前完成。
func (s *Service) InitializeOwner(ctx context.Context, in InitializeCommand) (InitializationResult, error) {
	email, err := domain.NewEmail(in.Email)
	if err != nil {
		return InitializationResult{}, err
	}
	if err = domain.ValidatePassword(in.Password); err != nil {
		return InitializationResult{}, err
	}
	if err = domain.ValidateDisplayName(in.DisplayName); err != nil {
		return InitializationResult{}, err
	}
	hash, err := s.deps.Passwords.Hash(ctx, in.Password)
	if err != nil {
		return InitializationResult{}, err
	}
	id, err := cryptoutil.NewID()
	if err != nil {
		return InitializationResult{}, err
	}
	account, err := domain.NewAccount(domain.AccountID(id), email, in.DisplayName, hash, "", "", time.Now().UTC())
	if err != nil {
		return InitializationResult{}, err
	}
	var result InitializationResult
	err = s.deps.Work.Within(ctx, func(tx Transaction) error {
		if tx.InitialOrganization == nil {
			return domain.ErrUnavailable
		}
		if err := tx.Accounts.LockEmail(ctx, "system:initialization"); err != nil {
			return err
		}
		exists, err := tx.Accounts.HasAccounts(ctx)
		if err != nil {
			return err
		}
		if exists {
			return domain.ErrConflict
		}
		if err = tx.Accounts.InsertAccount(ctx, account); err != nil {
			return err
		}
		org, err := tx.InitialOrganization.Initialize(ctx, organization.InitializationCommand{UserID: id, Name: in.OrganizationName})
		if err != nil {
			return err
		}
		result = InitializationResult{UserID: id, OrganizationID: org.ID}
		return nil
	})
	if err != nil {
		return InitializationResult{}, err
	}
	return result, nil
}
