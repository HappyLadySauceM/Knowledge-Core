// Package contracts exposes authorized content reference descriptions.
// Package contracts 暴露经过授权的内容引用说明。
package contracts

import "context"

type ReferenceRequest struct{ OrganizationID, ActorID, Kind, ID, Slot string }
type ReferenceInfo struct {
	Readable bool
	Title    string
}
type ReferenceReader interface {
	ReadReference(context.Context, ReferenceRequest) (ReferenceInfo, error)
}
