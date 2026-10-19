package assembly

import (
	"context"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	infrastructure "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/infrastructure"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
	"gorm.io/gorm"
)

type boundCollaborationWork struct{ ports collaboration.Transaction }

func (w boundCollaborationWork) Within(ctx context.Context, fn func(collaboration.Transaction) error) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	return fn(w.ports)
}
func sourceAccess(tx *gorm.DB, telemetry *observability.Runtime) contracts.SourceAccess {
	return collaboration.New(boundCollaborationWork{collaboration.Transaction{Store: infrastructure.NewStore(tx), Memberships: membershipReader{NewOrganizationWork(tx, telemetry).ports(tx)}}})
}
