package application

import (
	"errors"
	"fmt"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	"reflect"
	"testing"
)

func TestSnapshotSourcesPreserveEveryDocumentAndAssetRestriction(t *testing.T) {
	s := Snapshot{Documents: []content.Document{{SourceGroups: []string{"b", "a"}}}, Assets: []media.Asset{{SourceGroups: []string{"c", "b"}}}}
	groups, e := snapshotSources(s)
	if e != nil || !reflect.DeepEqual(groups, []string{"a", "b", "c"}) {
		t.Fatal(groups, e)
	}
	groups[0] = "changed"
	if s.Documents[0].SourceGroups[1] != "a" {
		t.Fatal("source union mutated fixed snapshot")
	}
	s.Assets[0].SourceGroups = nil
	for i := 0; i < 17; i++ {
		s.Assets[0].SourceGroups = append(s.Assets[0].SourceGroups, fmt.Sprint(i))
	}
	if _, e = snapshotSources(s); !errors.Is(e, ErrCapacity) {
		t.Fatal("source budget was silently truncated", e)
	}
}
