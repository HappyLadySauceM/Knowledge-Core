package contracts

import "context"

type AccessRequest struct {
	OrganizationID, ActorID string
	GroupIDs                []string
}

// SourceAccess checks current private-group membership inside the consumer's transaction.
// SourceAccess 在消费方事务中检查当前私群成员资格。
type SourceAccess interface {
	CheckGroups(context.Context, AccessRequest) error
	GroupReaders(context.Context, AccessRequest) ([]string, error)
	ReadableGroups(context.Context, string, string) ([]string, error)
}
