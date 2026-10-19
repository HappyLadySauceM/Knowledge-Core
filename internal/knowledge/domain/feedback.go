package domain

import "time"

type FeedbackState struct {
	ID, OrganizationID, EntryID, ActorID, Reason, CandidateID string
	Revision                                                  int64
	Helpful                                                   bool
	CreatedAt                                                 time.Time
}
type Feedback struct{ state FeedbackState }

func NewFeedback(s FeedbackState) (Feedback, error) {
	if !validID(s.ID) || !validID(s.OrganizationID) || !validID(s.EntryID) || !validID(s.ActorID) || s.Revision < 1 || s.CreatedAt.IsZero() || (!s.Helpful && !text(s.Reason, 2000)) || (s.Helpful && s.Reason != "") || (s.CandidateID != "" && (!validID(s.CandidateID) || s.Helpful)) {
		return Feedback{}, ErrInvalid
	}
	s.CreatedAt = s.CreatedAt.UTC().Truncate(time.Microsecond)
	return Feedback{state: s}, nil
}
func (f Feedback) Snapshot() FeedbackState { return f.state }
