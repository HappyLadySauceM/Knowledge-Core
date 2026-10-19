package contracts

import "context"

type DocumentRequest struct {
	ActorID, OrganizationID, ID, Action string
	Revision                            int64
}
type Document struct {
	SourceGroups                                                                                  []string
	ID, OrganizationID, OwnerID, EditorID, EditorAgentID, Title, Slug, Body, Category, Visibility string
	Tags                                                                                          []string
	Revision, PublishedRevision, Version                                                          int64
}
type DocumentMutation struct {
	SourceGroups                                 []string
	ActorID, AgentID, OrganizationID, ID, Action string
	ExpectedVersion, ExpectedRevision            int64
	Title, Slug, Body, Category                  *string
	Tags                                         *[]string
}
type DocumentResult struct {
	Document   Document
	ProposalID string
}
type Documents interface {
	RestrictedReaders(context.Context, DocumentRequest) ([]string, error)
	ReadDocument(context.Context, DocumentRequest) (Document, error)
	MutateDocument(context.Context, DocumentMutation) (DocumentResult, error)
}
