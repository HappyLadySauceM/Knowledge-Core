// Package contracts exposes attachment references without storage details.
// Package contracts 暴露附件引用，不泄露存储细节。
package contracts

import (
	"context"
	"regexp"
	"slices"
)

var assetReference = regexp.MustCompile(`asset:([\w-]+)`)

// IDs returns the unique stable IDs in Markdown; callers must still authorize every ID.
// IDs 返回 Markdown 中去重的稳定 ID；调用方仍须逐项授权。
func IDs(body string) []string {
	ids := []string{}
	for _, m := range assetReference.FindAllStringSubmatch(body, -1) {
		ids = append(ids, m[1])
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

type ReferenceSet struct {
	OrganizationID, ActorID, Kind, ConsumerID, Slot string
	AssetIDs                                        []string
	Public                                          bool
	RequireImage                                    bool
}

// References must be bound to the consumer's transaction, including removal and audit.
// References 必须绑定消费方的事务，包括移除和审计。
type References interface {
	SourceGroups(context.Context, string, string, []string) ([]string, error)
	Replace(context.Context, ReferenceSet) error
	Remove(context.Context, string, string, string) error
}
