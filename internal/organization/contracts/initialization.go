package contracts

import "context"

type InitialOrganization struct{ ID, Name string }
type InitializationCommand struct{ UserID, Name string }

// Initializer creates the initial organization in the caller's transaction.
// Initializer 在调用者事务内创建初始组织。
type Initializer interface {
	Initialize(context.Context, InitializationCommand) (InitialOrganization, error)
}
