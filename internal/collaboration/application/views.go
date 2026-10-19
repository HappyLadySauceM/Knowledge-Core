package application

import "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/domain"

func domainParticipants(values []Participant) []domain.Participant {
	out := make([]domain.Participant, 0, len(values))
	for _, p := range values {
		out = append(out, domain.Participant{ID: p.ID, Kind: p.Kind})
	}
	return out
}
func participantViews(values []domain.Participant) []Participant {
	out := make([]Participant, 0, len(values))
	for _, p := range values {
		out = append(out, Participant{ID: p.ID, Kind: p.Kind})
	}
	return out
}
func referenceViews(values []domain.ReferenceState) []Reference {
	out := make([]Reference, 0, len(values))
	for _, r := range values {
		out = append(out, Reference{ID: r.ID, Kind: r.Kind, Revision: r.Revision})
	}
	return out
}
