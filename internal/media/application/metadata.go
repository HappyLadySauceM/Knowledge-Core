package application

import (
	"context"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
)

// ReadMetadata reuses current asset and source authorization inside the consumer transaction.
// ReadMetadata 在消费方事务内复用当前附件及来源授权。
func ReadMetadata(ctx context.Context, tx Transaction, r contracts.AssetRequest) (out contracts.Asset, err error) {
	defer func() { err = assetError(err) }()
	a, e := authorize(ctx, tx, r.ActorID, r.OrganizationID, r.ID, false)
	if e != nil {
		return out, e
	}
	v := view(a)
	v.SourceGroups, e = assetSources(ctx, tx, r.ActorID, r.OrganizationID, r.ID, false)
	if e != nil {
		return out, e
	}
	return asset(v), nil
}
