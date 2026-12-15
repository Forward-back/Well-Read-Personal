package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCardTextDropsDuplicateHeading(t *testing.T) {
	got := cardText("架构总览", "# 架构总览\n\n第一段正文", 400)
	require.Equal(t, "架构总览\n第一段正文", got)

	got = cardText("架构总览 > 系统分层", "## 系统分层\n内容", 300)
	require.Equal(t, "架构总览 > 系统分层\n内容", got)

	got = cardText("架构总览 / 系统分层", "## 系统分层\n内容", 300)
	require.Equal(t, "架构总览 / 系统分层\n内容", got)
}

func TestCardTextKeepsDistinctHeading(t *testing.T) {
	got := cardText("架构总览", "## 系统分层\n内容", 400)
	require.Equal(t, "架构总览\n## 系统分层\n内容", got)
}

func TestCardTextCollapsesBlankLines(t *testing.T) {
	got := cardText("标题", "第一行   \n\n\n\n第二行\t\n\n", 400)
	require.Equal(t, "标题\n第一行\n\n第二行", got)
}

func TestCardTextTruncatesOnLineBoundary(t *testing.T) {
	got := cardText("T", "aaaa\nbbbb\ncccc", 10)
	require.Equal(t, "T\naaaa\nbbbb", got)

	// First line longer than the budget is cut with UTF-8 safety.
	got = cardText("标题", "很长的单行内容", 9)
	require.Equal(t, "标题\n很长的", got)
}

func TestCardTextDropsDanglingTableHeader(t *testing.T) {
	got := cardText("表格", "说明\n| A | B |\n| --- | --- |", 400)
	require.Equal(t, "表格\n说明", got)

	got = cardText("表格", "说明\n| A | B |\n| --- | --- |\n| 1 | 2 |", 400)
	require.Equal(t, "表格\n说明\n| A | B |\n| --- | --- |\n| 1 | 2 |", got)

	// Truncation that cuts after the separator row leaves a dangling header.
	got = cardText("T", "说明\n| A | B |\n| --- | --- |\n| 1 | 2 |", 25)
	require.Equal(t, "T\n说明", got)
}

func TestCardTextEmptyBody(t *testing.T) {
	require.Equal(t, "标题", cardText("标题", "   \n\n", 400))
	require.Equal(t, "", cardText("", "", 400))
	require.Equal(t, "正文", cardText("", "正文", 400))
}
