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
	}
}

func TestInvalidTermActionDoesNotFallThroughToUpdate(t *testing.T) {
	service := New(nil, nil)
	if err := service.SaveTerm(t.Context(), Term{Kind: "tags", Slug: "notes", Name: "随笔"}, 0); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}
