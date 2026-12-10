package engine

import (
	"context"
	"fmt"
	"strings"

	"gaze/internal/types"
)

// NewYLSWEngineWithAudit wraps the YLSW engine with a retrieval audit sink.
func NewYLSWEngineWithAudit(sink RetrievalAuditSink) RAGEngine {
	return &auditedEngine{inner: NewYLSWEngine(), sink: sink}
}

type auditedEngine struct {
	inner RAGEngine
	sink  RetrievalAuditSink
}

func (e *auditedEngine) StreamChat(
	ctx context.Context,
	question string,
	knowledgeBaseIDs []string,
	skill *types.SkillInjection,
	answerMode string,
	onDelta func(string),
	onReferences func([]*types.SearchResult),
	onStage func(stage string, counts map[string]int, tMs int64, detail map[string]interface{}),
) (string, []*types.SearchResult, error) {
	answer, refs, err := e.inner.StreamChat(
		ctx, question, knowledgeBaseIDs, skill, answerMode,
		onDelta, onReferences, onStage,
	)
	e.emit(ctx, question, knowledgeBaseIDs, refs, err)
	return answer, refs, err
}

func (e *auditedEngine) StreamChatOptions(
	ctx context.Context,
	question string,
	knowledgeBaseIDs []string,
	opts ChatOptions,
	skill *types.SkillInjection,
	answerMode string,
	onDelta func(string),
	onReferences func([]*types.SearchResult),
	onStage func(stage string, counts map[string]int, tMs int64, detail map[string]interface{}),
) (string, []*types.SearchResult, error) {
	graph, ok := e.inner.(GraphRAGEngine)
	if !ok {
		answer, refs, err := e.inner.StreamChat(ctx, question, knowledgeBaseIDs, skill, answerMode,
			onDelta, onReferences, onStage)
		e.emit(ctx, question, knowledgeBaseIDs, refs, err)
		return answer, refs, err
	}
	answer, refs, err := graph.StreamChatOptions(
		ctx, question, knowledgeBaseIDs, opts, skill, answerMode,
		onDelta, onReferences, onStage,
	)
	e.emit(ctx, question, knowledgeBaseIDs, refs, err)
	return answer, refs, err
}

func (e *auditedEngine) SearchNodes(
	ctx context.Context,
	queries []string,
	knowledgeBaseIDs []string,
	opts SearchOptions,
	topK int,
) ([]*types.SearchResult, error) {
	graph, ok := e.inner.(GraphRAGEngine)
	if !ok {
		if len(opts.DocumentIDs)+len(opts.DocumentKinds)+len(opts.NodeKinds)+len(opts.NodeIDs)+len(opts.SectionIDs) > 0 {
			// Widening a scoped request to a plain KB search would return
			// chunks outside the caller's scope; let the caller degrade.
			return nil, fmt.Errorf("search scope requires a graph-capable engine")
		}
		results, err := e.inner.Search(ctx, queries, knowledgeBaseIDs, topK)
		e.emit(ctx, strings.Join(queries, " | "), knowledgeBaseIDs, results, err)
		return results, err
	}
	results, err := graph.SearchNodes(ctx, queries, knowledgeBaseIDs, opts, topK)
	e.emit(ctx, strings.Join(queries, " | "), knowledgeBaseIDs, results, err)
	return results, err
}

func (e *auditedEngine) Search(
	ctx context.Context,
	queries []string,
	knowledgeBaseIDs []string,
	topK int,
) ([]*types.SearchResult, error) {
	results, err := e.inner.Search(ctx, queries, knowledgeBaseIDs, topK)
	e.emit(ctx, strings.Join(queries, " | "), knowledgeBaseIDs, results, err)
	return results, err
}

func (e *auditedEngine) SearchDocuments(
	ctx context.Context,
	queries []string,
	knowledgeBaseIDs []string,
	documentIDs []string,
	topK int,
) ([]*types.SearchResult, error) {
	results, err := e.inner.SearchDocuments(ctx, queries, knowledgeBaseIDs, documentIDs, topK)
	e.emit(ctx, strings.Join(queries, " | "), knowledgeBaseIDs, results, err)
	return results, err
}

func (e *auditedEngine) IngestDocument(
	ctx context.Context,
	knowledgeBaseID, documentID, fileName, fileType, markdown string,
	chunks []IngestChunk,
	meta *DocumentMetadata,
) error {
	return e.inner.IngestDocument(
		ctx, knowledgeBaseID, documentID, fileName, fileType, markdown, chunks, meta,
	)
}

func (e *auditedEngine) DeleteDocument(ctx context.Context, documentID string) error {
	return e.inner.DeleteDocument(ctx, documentID)
}

func (e *auditedEngine) UpdateDocumentMetadata(
	ctx context.Context, knowledgeBaseID, documentID string, meta *DocumentMetadata,
) error {
	return e.inner.UpdateDocumentMetadata(ctx, knowledgeBaseID, documentID, meta)
}

func (e *auditedEngine) ListDocumentIDs(ctx context.Context) ([]string, error) {
	return e.inner.ListDocumentIDs(ctx)
}

func (e *auditedEngine) IndexStatus(ctx context.Context) (*IndexStatus, error) {
	return e.inner.IndexStatus(ctx)
}

func (e *auditedEngine) emit(
	ctx context.Context,
	query string,
	knowledgeBaseIDs []string,
	results []*types.SearchResult,
	callErr error,
) {
	if e.sink == nil {
		return
	}
	caller := types.CallerFromContext(ctx).Normalize()
	principal := "member"
	if strings.TrimSpace(caller.UserID) == "" {
		principal = "portal"
	}
	hitDocIDs := make([]string, 0, len(results))
	for _, result := range results {
		if result != nil && result.KnowledgeID != "" {
			hitDocIDs = append(hitDocIDs, result.KnowledgeID)
		}
	}
	event := RetrievalAuditEvent{
		TenantID:         caller.TenantID,
		UserID:           caller.UserID,
		PrincipalKind:    principal,
		Query:            query,
		KnowledgeBaseIDs: knowledgeBaseIDs,
		HitDocumentIDs:   hitDocIDs,
	}
	if sessionID, ok := types.SessionIDFromContext(ctx); ok {
		event.SessionID = sessionID
	}
	switch {
	case callErr != nil:
		event.Decision = "error"
		event.Error = callErr.Error()
	case len(results) == 0:
		event.Decision = "empty"
	default:
		event.Decision = "ok"
	}
	e.sink.LogRetrieval(ctx, event)
}
