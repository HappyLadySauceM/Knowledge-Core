package contracts

import "context"

type ExtractionRequest struct{ OrganizationID, ExtractionID, InitiatorID, AgentID, GroupID string }
type ExtractionQueue interface {
	LockExtractions(context.Context) error
	EnqueueExtraction(context.Context, ExtractionRequest) (string, error)
}
