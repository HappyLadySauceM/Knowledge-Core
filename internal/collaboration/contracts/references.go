package contracts

import "context"

type ReferenceRequest struct{ OrganizationID, ActorID, GroupID, Slot string }
type ReferenceInfo struct {
	Readable bool
	Title    string
}

// ReferenceReader describes only messages whose group and every source remain readable.
// ReferenceReader 仅描述群资格及全部来源仍可读取的消息引用。
type ReferenceReader interface {
	ReadReference(context.Context, ReferenceRequest) (ReferenceInfo, error)
}
