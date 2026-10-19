package contracts

import "context"

type ReferenceRequest struct{ OrganizationID, ActorID, Kind, ID string }
type ReferenceInfo struct {
	Readable bool
	Title    string
}
type ReferenceReader interface {
	ReadReference(context.Context, ReferenceRequest) (ReferenceInfo, error)
}
