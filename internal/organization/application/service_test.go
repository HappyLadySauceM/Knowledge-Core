package application

import (
	"context"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
)

type transferRepositoryStub struct{ Repository }

type mailCipherStub struct{}

func (mailCipherStub) Seal(value string) (string, error) { return value, nil }

// TestOwnershipTransferRequiresRecentAuthentication keeps the sensitive-use-case rule in the application layer.
// TestOwnershipTransferRequiresRecentAuthentication 确保近期认证规则由组织应用层执行。
func TestOwnershipTransferRequiresRecentAuthentication(t *testing.T) {
	service, err := New(transferRepositoryStub{}, mailCipherStub{}, "https://app.example.com")
	if err != nil {
		t.Fatal(err)
	}
	err = service.Transfer(context.Background(), "user-id", "organization-id", "membership-id", time.Now().Add(-11*time.Minute).Unix())
	if err != domain.ErrReauthenticationRequired {
		t.Fatalf("transfer error = %v, want recent authentication requirement", err)
	}
}
