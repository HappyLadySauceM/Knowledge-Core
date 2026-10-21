package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"time"
)

type InitializeCommand struct{ Email, Username, Password, DisplayName, OrganizationName string }
type InitializationResult struct{ UserID, OrganizationID string }

// InitializeOwner provisions a fresh deployment; hashing happens before the atomic account/organization transaction.
// An empty password selects the public default credentials and forces a password change at first login.
// InitializeOwner 初始化全新部署；密码计算在账号与组织的原子事务之前完成。
// 密码为空时采用公开默认凭据，并强制首次登录修改密码。
func (s *Service) InitializeOwner(ctx context.Context, in InitializeCommand) (InitializationResult, error) {
	email, err := domain.NewEmail(in.Email)
	if err != nil {
		return InitializationResult{}, err
	}
	username, err := domain.NormalizeUsername(in.Username)
	if err != nil {
		return InitializationResult{}, err
	}
	password, mustChangePassword := in.Password, false
	if password == "" {
		password, mustChangePassword = domain.DefaultInitialPassword, true
	} else if err = domain.ValidatePassword(password); err != nil {
		return InitializationResult{}, err
	}
	if err = domain.ValidateDisplayName(in.DisplayName); err != nil {
		return InitializationResult{}, err
	}
	hash, err := s.deps.Passwords.Hash(ctx, password)
	if err != nil {
		return InitializationResult{}, err
	}
	id, err := cryptoutil.NewID()
	if err != nil {
		return InitializationResult{}, err
	}
	account, err := domain.NewAccount(domain.AccountID(id), email, username, in.DisplayName, hash, "", "", mustChangePassword, time.Now().UTC())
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
