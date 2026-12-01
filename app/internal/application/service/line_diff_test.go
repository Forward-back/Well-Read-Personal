package service

import (
	"strings"
	"testing"

	"gaze/internal/types"
)

func diffSummary(rows []types.DiffLine) (same, add, del int) {
	for _, row := range rows {
		switch row.Type {
		case "same":
			same++
		case "add":
			add++
		case "del":
			del++
		}
	}
	return
}

func TestBuildLineDiffBasic(t *testing.T) {
	rows := buildLineDiff("a\nb\nc", "a\nB\nc")
	want := []types.DiffLine{
		{Type: "same", Text: "a"},
		{Type: "del", Text: "b"},
		{Type: "add", Text: "B"},
		{Type: "same", Text: "c"},
	}
	if len(rows) != len(want) {
		t.Fatalf("rows = %d, want %d: %+v", len(rows), len(want), rows)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Fatalf("row %d = %+v, want %+v", i, rows[i], want[i])
		}
	}
}

func TestBuildLineDiffPrefixSuffixAndEmpty(t *testing.T) {
	rows := buildLineDiff("x\ny", "x\ny\nz")
	same, add, del := diffSummary(rows)
	if same != 2 || add != 1 || del != 0 {
		t.Fatalf("summary = %d/%d/%d: %+v", same, add, del, rows)
	}
	if rows := buildLineDiff("", "only"); len(rows) != 1 || rows[0].Type != "add" {
		t.Fatalf("empty-old diff = %+v", rows)
	}
	if rows := buildLineDiff("only", ""); len(rows) != 1 || rows[0].Type != "del" {
		t.Fatalf("empty-new diff = %+v", rows)
	}
}

func TestBuildLineDiffCapFallsBackAndTruncates(t *testing.T) {
	var oldLines, newLines []string
	for i := 0; i < 900; i++ {
		oldLines = append(oldLines, "old-line-"+string(rune('a'+i%26)))
		newLines = append(newLines, "new-line-"+string(rune('a'+i%26)))
	}
	rows := buildLineDiff(strings.Join(oldLines, "\n"), strings.Join(newLines, "\n"))
	if len(rows) != lineDiffMaxRows+1 {
		t.Fatalf("rows = %d, want capped %d + marker", len(rows), lineDiffMaxRows)
	}
	last := rows[len(rows)-1]
	if last.Type != "skip" || !strings.Contains(last.Text, "已截断") {
		t.Fatalf("last row = %+v", last)
	}
}
