package application

import (
	"testing"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/contracts"
)

// TestExtractionExtraSourcesKeepReferenceKind keeps file references distinct from documents
// so the extraction check does not reject them with a wrong kind.
// TestExtractionExtraSourcesKeepReferenceKind 保持 file 引用与 document 引用可区分，
// 避免提炼校验因错误的 Kind 拒绝有效引用。
func TestExtractionExtraSourcesKeepReferenceKind(t *testing.T) {
	context := contracts.ExtractionContext{AdditionalSources: []contracts.ExtractionSource{{GroupID: "group-1", MessageIDs: []string{"message-1"}, References: []contracts.ExtractionReference{{Kind: "file", ID: "asset-1"}, {Kind: "document", ID: "doc-1", Revision: 2}}}}}
	out := extractionExtraSources(context)
	if len(out) != 1 || len(out[0].References) != 2 {
		t.Fatal("extra sources were not mapped", out)
	}
	if out[0].References[0].Kind != "file" || out[0].References[0].ID != "asset-1" {
		t.Fatal("file reference was converted to a document", out[0].References[0])
	}
	if out[0].References[1].Kind != "document" || out[0].References[1].Revision != 2 {
		t.Fatal("document reference lost its kind or revision", out[0].References[1])
	}
}

func TestExtractionCandidatesKeepSnakeCaseEvidenceAndFragments(t *testing.T) {
	input := `{"candidates":[{"domain":"Release","change":"new","reason":"fixed evidence","skill_instruction":"Keep explicit authority","content":{"conclusion":"Review first","evidence":"Message","scope":"Release","example":"Review then publish","questions":[],"fragments":[{"id":"fragment-1","title":"Rule","text":"Review first","source_message_ids":["message-1"]}]},"message_ids":["message-1"]}]}`
	rows, failure := extractionCandidates(input, "succeeded")
	if failure != "" || len(rows) != 1 {
		t.Fatal("structured candidate rejected", failure, rows)
	}
	row := rows[0]
	if row.SkillInstruction != "Keep explicit authority" || len(row.MessageIDs) != 1 || row.MessageIDs[0] != "message-1" {
		t.Fatal("snake-case fields were lost", row)
	}
	if len(row.Content.Fragments) != 1 || len(row.Content.Fragments[0].SourceMessageIDs) != 1 || row.Content.Fragments[0].SourceMessageIDs[0] != "message-1" {
		t.Fatal("fragment evidence was dropped", row.Content)
	}
	for _, invalid := range []string{`{"candidates":[],"unexpected":true}`, input + `{}`} {
		if _, failure := extractionCandidates(invalid, "succeeded"); failure == "" {
			t.Fatal("accepted malformed structured output", invalid)
		}
	}
}
