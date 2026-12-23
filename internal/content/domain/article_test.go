package domain

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func testArticle(t *testing.T) Article {
	t.Helper()
	a, err := NewArticle(ArticleState{ID: "00000000-0000-4000-8000-000000000001", OrganizationID: "00000000-0000-4000-8000-000000000002", OwnerID: "00000000-0000-4000-8000-000000000003", Title: "First", Slug: "first", Tags: []string{"tag"}, Visibility: "organization"})
	if err != nil {
		t.Fatal(err)
	}
	return a
}
func TestArticlePublicationConflictAndDetachedState(t *testing.T) {
	a := testArticle(t)
	copy := a.Snapshot()
	copy.Tags[0] = "changed"
	if a.Snapshot().Tags[0] != "tag" {
		t.Fatal("shared collection")
	}
	if err := a.Publish(1); err != nil {
		t.Fatal(err)
	}
	before := a.Snapshot()
	if err := a.Unpublish(before.Version - 1); !errors.Is(err, ErrConflict) || !reflect.DeepEqual(before, a.Snapshot()) {
		t.Fatal("stale withdrawal mutated state", err)
	}
	if err := a.Revise(a.Snapshot().OwnerID, 1, "Next", "first", "draft", "", nil, "organization", false); err != nil || a.Snapshot().PublishedRevision != 1 {
		t.Fatal("revision changed published pointer", err)
	}
	if err := a.Publish(1); !errors.Is(err, ErrConflict) {
		t.Fatal("stale draft published", err)
	}
	if err := a.Unpublish(a.Snapshot().Version); err != nil || a.Snapshot().PublishedRevision != 0 {
		t.Fatal(err)
	}
}
func TestArticlePermissionDefaultsAndInputBounds(t *testing.T) {
	a := testArticle(t)
	if !a.CanAccess("other", "member", "edit") || a.CanAccess("other", "member", "publish") || a.CanAccess("other", "unknown", "read") || a.CanAccess("other", "owner", "unknown") {
		t.Fatal("permission matrix changed")
	}
	state := a.Snapshot()
	state.Visibility = "private"
	a, err := RestoreArticle(state)
	if err != nil {
		t.Fatal(err)
	}
	if a.CanAccess("other", "member", "read") {
		t.Fatal("private article exposed")
	}
	if err := ValidateSite("站点", strings.Repeat("界", 2000)); err != nil {
		t.Fatal(err)
	}
	if err := ValidateSite("site", string([]byte{0xff})); !errors.Is(err, ErrInvalid) {
		t.Fatal("invalid UTF-8 accepted")
	}
}

func TestArticlePlainFieldsRejectControlCharacters(t *testing.T) {
	for _, field := range []string{"title", "category", "tag"} {
		state := testArticle(t).Snapshot()
		switch field {
		case "title":
			state.Title = "bad\x00title"
		case "category":
			state.Category = "bad\ncategory"
		case "tag":
			state.Tags = []string{"bad\ttag"}
		}
		if _, err := RestoreArticle(state); !errors.Is(err, ErrInvalid) {
			t.Fatal("control characters accepted", field)
		}
	}
}

func TestRevisionDeletionProtectsDraftAndPublication(t *testing.T) {
	a := testArticle(t)
	if err := a.Publish(1); err != nil {
		t.Fatal(err)
	}
	for i := int64(1); i <= 2; i++ {
		if err := a.Revise(a.Snapshot().OwnerID, i, "Next", "first", "draft", "", nil, "organization", false); err != nil {
			t.Fatal(err)
		}
	}
	for revision, want := range map[int64]error{0: ErrInvalid, 1: ErrConflict, 2: nil, 3: ErrConflict, 4: ErrNotFound} {
		if err := a.CheckRevisionDeletion(revision); !errors.Is(err, want) {
			t.Errorf("revision %d: got %v, want %v", revision, err, want)
		}
	}
}
