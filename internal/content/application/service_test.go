package application

import (
	"context"
	"errors"
	"testing"
)

type workFunc func(context.Context, func(Transaction) error) error

func (w workFunc) Within(ctx context.Context, fn func(Transaction) error) error { return w(ctx, fn) }

func TestHistoryPaginationRejectsInvalidRequestsBeforeTransaction(t *testing.T) {
	service := New(workFunc(func(context.Context, func(Transaction) error) error {
		t.Fatal("invalid pagination opened transaction")
		return nil
	}), nil)
	for _, query := range []ArticleQuery{{Offset: -1}, {Limit: 101}, {Limit: -1}} {
		if _, err := service.Revisions(context.Background(), query); !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
		if _, err := service.Proposals(context.Background(), query); !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
	}
}
func TestFailedProposalDoesNotReturnUncommittedCandidate(t *testing.T) {
	failure := errors.New("transaction failed")
	service := New(workFunc(func(context.Context, func(Transaction) error) error { return failure }), nil)
	proposal, err := service.Propose(context.Background(), ProposalCommand{ArticleID: "article", ActorID: "actor", Title: "Candidate", Body: "candidate"})
	if !errors.Is(err, failure) || proposal.ID != "" {
		t.Fatal("failed proposal returned an uncommitted candidate")
	}
}
