package contracts

import (
	"context"
	"time"
)

type WindowRequest struct {
	OrganizationID, ActorID, GroupID string
	After                            int64
	Limit                            int
	HeadOnly                         bool
}
type WindowMessage struct {
	ID, Body  string
	Sequence  int64
	CreatedAt time.Time
	Source    MessageSource
}
type MessageWindow struct {
	OrganizationID, InitiatorID, GroupID, OwnerID string
	After, Through, HeadSequence                  int64
	HeadAt                                        time.Time
	HasMore                                       bool
	Messages                                      []WindowMessage
	SourceGroups, AssetIDs                        []string
}

// MessageWindows captures a bounded human-only range while serializing its boundary with message insertion.
// MessageWindows 在消息写入互斥边界内固定有界人类消息范围，Agent 回复不会重置该范围。
type MessageWindows interface {
	CaptureWindow(context.Context, WindowRequest) (MessageWindow, error)
	CheckWindow(context.Context, MessageWindow, string) error
}
