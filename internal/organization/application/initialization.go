package application

import (
	"context"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
)

// DeploymentReader supplies persisted organization facts without exposing storage details.
// DeploymentReader 提供持久化的组织事实，不暴露存储实现。
type DeploymentReader interface {
	OrganizationCount(context.Context) (int64, error)
}

// ValidateDeployment permits empty initialization and a single organization; imported multi-organization data is rejected.
// ValidateDeployment 允许空库初始化和单组织运行，拒绝导入的多组织数据。
// Storage and cancellation errors are returned unchanged; validation never modifies existing data.
// 存储与取消错误原样返回；校验不会修改已有数据。
func ValidateDeployment(ctx context.Context, reader DeploymentReader) error {
	count, err := reader.OrganizationCount(ctx)
	if err != nil {
		return err
	}
	if count > 1 {
		return errors.New("deployment contains multiple organizations; only one organization is supported")
	}
	return nil
}

// InitializeOrganization creates owner membership and organization atomically using bound ports.
// InitializeOrganization 使用绑定端口原子创建所有者成员与组织。
func InitializeOrganization(ctx context.Context, in contracts.InitializationCommand, tx Transaction) (contracts.InitialOrganization, error) {
	if err := tx.Organizations.RequireEmptyDeployment(ctx); err != nil {
		return contracts.InitialOrganization{}, err
	}
	id, err := cryptoutil.NewID()
	if err != nil {
		return contracts.InitialOrganization{}, err
	}
	member, err := cryptoutil.NewID()
	if err != nil {
		return contracts.InitialOrganization{}, err
	}
	org, err := domain.NewOrganization(domain.OrganizationID(id), in.Name, domain.MembershipID(member), in.UserID)
	if err != nil {
		return contracts.InitialOrganization{}, err
	}
	membership, err := domain.NewMembership(domain.MembershipID(member), domain.OrganizationID(id), in.UserID, domain.RoleAdmin)
	if err != nil {
		return contracts.InitialOrganization{}, err
	}
	if err = tx.Organizations.InsertOrganization(ctx, org); err != nil {
		return contracts.InitialOrganization{}, err
	}
	if err = tx.Memberships.InsertMembership(ctx, membership); err != nil {
		return contracts.InitialOrganization{}, err
	}
	if err = auditEvents(ctx, tx, org.Events()); err != nil {
		return contracts.InitialOrganization{}, err
	}
	return contracts.InitialOrganization{ID: id, Name: org.Snapshot().Name}, nil
}
