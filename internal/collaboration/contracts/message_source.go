package contracts

import "context"

// MessageSource pins one explicitly selected message without granting reply or write authority.
// MessageSource 固定人类明确选择的消息，不授予回复或业务写权限。
type MessageSourceOrigin struct{ OrganizationID, GroupID, MessageID string }
type MessageSourceDocument struct {
	ID       string
	Revision int64
}
type MessageSource struct {
	Origin             MessageSourceOrigin
	Body               string
	SourceGroups       []string
	AssetIDs           []string
	DocumentReferences []MessageSourceDocument
}
type MessageSources interface {
	CaptureMessageSource(context.Context, MessageSourceOrigin, string) (MessageSource, error)
	CheckMessageSource(context.Context, MessageSource, string) error
}
