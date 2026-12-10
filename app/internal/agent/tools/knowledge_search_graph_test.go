package tools

import (
	"strings"
	"testing"

	"gaze/internal/types"
)

func TestKnowledgeIDsFromTargetsDeduplicates(t *testing.T) {
	targets := types.SearchTargets{
		&types.SearchTarget{KnowledgeIDs: []string{"a", "b"}},
		&types.SearchTarget{KnowledgeIDs: []string{"b", "c"}},
		nil,
	}
	ids := knowledgeIDsFromTargets(targets)
	if len(ids) != 3 {
		t.Fatalf("expected 3 ids, got %v", ids)
	}
}

func TestFormatGraphContextIsBoundedAndNonEvidence(t *testing.T) {
	blocks := []types.GraphRecallBlock{
		{Kind: "node_card", NodeID: "k:1", Text: "<script>" + strings.Repeat("中", 700)},
		{Kind: "relations", Text: strings.Repeat("r", 7000)},
	}
	out := formatGraphContext(blocks)
	if !strings.Contains(out, "<graph_context>") || !strings.Contains(out, "不是证据") {
		t.Fatalf("missing graph context wrapper: %s", out[:80])
	}
	if len(out) > 7000 {
		t.Fatalf("graph context is too large: %d", len(out))
	}
	if strings.Contains(out, "<script>") || !strings.Contains(out, "&lt;script&gt;") {
		t.Fatalf("card text was not escaped")
	}
}
