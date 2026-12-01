package service

import (
	"testing"

	"gaze/internal/types"
)

func makeTextChunk(id string, index int, content string, enabled bool, chunkType string) *types.Chunk {
	return &types.Chunk{
		ID: id, ChunkIndex: index, Content: content,
		IsEnabled: enabled, ChunkType: chunkType,
	}
}

func TestBuildQuestionGenerationBatches(t *testing.T) {
	var chunks []*types.Chunk
	for i := 0; i < 25; i++ {
		content := "body"
		if i == 3 {
			content = "   "
		}
		enabled := i != 5
		chunks = append(chunks, makeTextChunk(
			"chunk-"+string(rune('a'+i)), i, content, enabled, types.ChunkTypeText,
		))
	}
	// Parent rows and disabled/empty chunks must be filtered out.
	chunks = append(chunks,
		makeTextChunk("parent-1", 0, "parent body", true, types.ChunkTypeParentText),
		makeTextChunk("empty-text", 26, "", true, types.ChunkTypeText),
	)

	payloads := buildQuestionGenerationBatches(7, "kb-1", "doc-1", 99, chunks)
	if len(payloads) != 2 {
		t.Fatalf("expected 2 batches, got %d", len(payloads))
	}
	if got := payloads[0].QuestionCount; got != 10 {
		t.Fatalf("question count should clamp to 10, got %d", got)
	}
	if got := len(payloads[0].ChunkIDs); got != 20 {
		t.Fatalf("first batch should hold 20 chunks, got %d", got)
	}
	if got := len(payloads[1].ChunkIDs); got != 3 {
		t.Fatalf("second batch should hold 3 chunks, got %d", got)
	}
	if payloads[0].NextChunkID != payloads[1].ChunkIDs[0] {
		t.Fatalf("first batch next boundary = %q, want %q", payloads[0].NextChunkID, payloads[1].ChunkIDs[0])
	}
	if payloads[1].PrevChunkID != payloads[0].ChunkIDs[19] {
		t.Fatalf("second batch prev boundary = %q, want %q", payloads[1].PrevChunkID, payloads[0].ChunkIDs[19])
	}
	for _, payload := range payloads {
		if payload.TenantID != 7 || payload.KnowledgeBaseID != "kb-1" || payload.KnowledgeID != "doc-1" {
			t.Fatalf("payload scope wrong: %+v", payload)
		}
		for _, id := range payload.ChunkIDs {
			if id == "parent-1" || id == "empty-text" || id == "chunk-f" {
				t.Fatalf("filtered chunk %q leaked into batches", id)
			}
		}
	}
}

func TestBuildQuestionGenerationBatchesDefaults(t *testing.T) {
	payloads := buildQuestionGenerationBatches(1, "kb", "doc", 0, []*types.Chunk{
		makeTextChunk("only", 0, "body", true, types.ChunkTypeText),
	})
	if len(payloads) != 1 {
		t.Fatalf("expected 1 batch, got %d", len(payloads))
	}
	if payloads[0].QuestionCount != 3 {
		t.Fatalf("question count should default to 3, got %d", payloads[0].QuestionCount)
	}
	if payloads[0].PrevChunkID != "" || payloads[0].NextChunkID != "" {
		t.Fatalf("single batch must not carry boundaries: %+v", payloads[0])
	}
	if empty := buildQuestionGenerationBatches(1, "kb", "doc", 3, nil); len(empty) != 0 {
		t.Fatalf("nil chunks should produce no payloads, got %d", len(empty))
	}
}
