// Package contracts publishes tenant-scoped organization access checks.
// Package contracts 发布组织范围内的访问检查。
package contracts

import "context"

type AccessRequest struct{ UserID, OrganizationID, Action string }
type Authorizer interface {
	CheckAccess(context.Context, AccessRequest) error
}
