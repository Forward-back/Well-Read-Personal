package service

import (
	"fmt"
	"strings"

	"gaze/internal/types"
)

// lineDiffLCSLimit bounds the quadratic LCS table; above it the middle block
// degrades to a delete-then-add block (same fallback as the frontend diff).
const lineDiffLCSLimit = 400

// lineDiffMaxRows caps the rows attached to a pending plan so a pathological
// pair of documents cannot bloat the dry-run payload.
const lineDiffMaxRows = 800

// buildLineDiff produces a line-level diff between two markdown texts using the
// same algorithm and ordering as the frontend gazeLineDiff util (common prefix
// and suffix trimmed, LCS in the middle, deletions before additions on ties).
func buildLineDiff(oldText, newText string) []types.DiffLine {
	oldLines := strings.Split(oldText, "\n")
	newLines := strings.Split(newText, "\n")
	if oldText == "" {
		oldLines = nil
	}
	if newText == "" {
		newLines = nil
	}

	start := 0
	for start < len(oldLines) && start < len(newLines) && oldLines[start] == newLines[start] {
		start++
	}
	oldEnd, newEnd := len(oldLines), len(newLines)
	for oldEnd > start && newEnd > start && oldLines[oldEnd-1] == newLines[newEnd-1] {
		oldEnd--
		newEnd--
	}

	rows := make([]types.DiffLine, 0, len(oldLines)+len(newLines))
	for _, line := range oldLines[:start] {
		rows = append(rows, types.DiffLine{Type: "same", Text: line})
	}
	oldMid, newMid := oldLines[start:oldEnd], newLines[start:newEnd]
	switch {
	case len(oldMid) == 0:
		for _, line := range newMid {
			rows = append(rows, types.DiffLine{Type: "add", Text: line})
		}
	case len(newMid) == 0:
		for _, line := range oldMid {
			rows = append(rows, types.DiffLine{Type: "del", Text: line})
		}
	case len(oldMid) > lineDiffLCSLimit || len(newMid) > lineDiffLCSLimit:
		for _, line := range oldMid {
			rows = append(rows, types.DiffLine{Type: "del", Text: line})
		}
		for _, line := range newMid {
			rows = append(rows, types.DiffLine{Type: "add", Text: line})
		}
	default:
		rows = append(rows, lcsLineDiff(oldMid, newMid)...)
	}
	for _, line := range oldLines[oldEnd:] {
		rows = append(rows, types.DiffLine{Type: "same", Text: line})
	}

	if len(rows) > lineDiffMaxRows {
		dropped := len(rows) - lineDiffMaxRows
		rows = rows[:lineDiffMaxRows]
		rows = append(rows, types.DiffLine{
			Type: "skip",
			Text: fmt.Sprintf("… 差异过长，已截断 %d 行（全文共 %d 行）", dropped, len(rows)+dropped),
		})
	}
	return rows
}

// lcsLineDiff walks a suffix-LCS table from the top-left, mirroring the
// frontend ordering (equal → same; otherwise delete when dp[i+1][j] >= dp[i][j+1]).
func lcsLineDiff(a, b []string) []types.DiffLine {
	n, m := len(a), len(b)
	dp := make([][]int32, n+1)
	for i := range dp {
		dp[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	rows := make([]types.DiffLine, 0, n+m)
	i, j := 0, 0
	for i < n && j < m {
		if a[i] == b[j] {
			rows = append(rows, types.DiffLine{Type: "same", Text: a[i]})
			i++
			j++
		} else if dp[i+1][j] >= dp[i][j+1] {
			rows = append(rows, types.DiffLine{Type: "del", Text: a[i]})
			i++
		} else {
			rows = append(rows, types.DiffLine{Type: "add", Text: b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		rows = append(rows, types.DiffLine{Type: "del", Text: a[i]})
	}
	for ; j < m; j++ {
		rows = append(rows, types.DiffLine{Type: "add", Text: b[j]})
	}
	return rows
}
