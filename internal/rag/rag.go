// Package rag runs the same retrieval and generation pipeline for web and benchmark.
package rag

import (
	"context"
	"errors"
	"strings"

	"github.com/pdd-tech/pdd-assistant/internal/llm"
	"github.com/pdd-tech/pdd-assistant/internal/search"
)

type Model interface {
	// Rewrite returns extra search queries, or none when rewriting is disabled.
	Rewrite(ctx context.Context, question string) ([]string, error)
	Complete(ctx context.Context, question string, docs []search.Document) (llm.Response, error)
}

type Service struct {
	index *search.Index
	model Model
	k     int
	depth int
}

type Result struct {
	Answer  string
	Sources []search.Hit // Actual context passed to the model.
	Ranked  []search.Hit // Full ranking for retrieval metrics.
	Refused bool
	Queries []string // Sub-queries added to the question for retrieval.
}

func New(index *search.Index, k, depth int, model Model) (*Service, error) {
	if index == nil || model == nil {
		return nil, errors.New("RAG: нужны индекс и клиент модели")
	}
	if k <= 0 || depth <= 0 {
		return nil, errors.New("RAG: k и глубина поиска должны быть положительными")
	}
	return &Service{index: index, model: model, k: k, depth: max(k, depth)}, nil
}

func (s *Service) Ask(ctx context.Context, question string) (Result, error) {
	// Rewriting only improves recall: if it fails, search by the question alone.
	queries, err := s.model.Rewrite(ctx, question)
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		queries = nil
	}
	ranked := s.index.Search(strings.Join(append([]string{question}, queries...), " "), s.depth)
	if len(ranked) == 0 {
		return Result{
			Queries: queries,
			Answer:  "По вашему вопросу ничего не нашлось в ПДД и главе 12 КоАП. Попробуйте сформулировать иначе.",
			Refused: true,
		}, nil
	}

	result := Result{Queries: queries, Ranked: ranked, Sources: ranked[:min(s.k, len(ranked))]}
	docs := make([]search.Document, len(result.Sources))
	for i, hit := range result.Sources {
		docs[i] = hit.Document
	}
	answer, err := s.model.Complete(ctx, question, docs)
	if err != nil {
		return result, err
	}
	result.Answer, result.Refused = answer.Answer, answer.Refused
	return result, nil
}
