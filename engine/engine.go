package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/vd09-projects/omni-context-engine/chunker"
	"github.com/vd09-projects/omni-context-engine/embed"
	"github.com/vd09-projects/omni-context-engine/extractor"
	"github.com/vd09-projects/omni-context-engine/model"
	"github.com/vd09-projects/omni-context-engine/storage"
)

// Config wires the pluggable components required by the engine.
type Config struct {
	Extractors extractor.Resolver
	Chunker    chunker.Chunker
	Embedder   embed.Embedder
	Storage    storage.Storage
	Answerer   Answerer // optional
}

// Answerer generates answers grounded in retrieved citations.
type Answerer interface {
	Answer(ctx context.Context, ns model.Namespace, question string, citations []model.Citation) (model.Answer, error)
}

// Engine orchestrates ingestion, retrieval, and optional answer generation.
type Engine struct {
	extractors extractor.Resolver
	chunker    chunker.Chunker
	embedder   embed.Embedder
	storage    storage.Storage
	answerer   Answerer
}

// New constructs an Engine after validating dependencies.
func New(cfg Config) (*Engine, error) {
	if cfg.Extractors == nil {
		return nil, errors.New("extractor resolver is required")
	}
	if cfg.Chunker == nil {
		return nil, errors.New("chunker is required")
	}
	if cfg.Embedder == nil {
		return nil, errors.New("embedder is required")
	}
	if cfg.Storage == nil {
		return nil, errors.New("storage is required")
	}
	return &Engine{
		extractors: cfg.Extractors,
		chunker:    cfg.Chunker,
		embedder:   cfg.Embedder,
		storage:    cfg.Storage,
		answerer:   cfg.Answerer,
	}, nil
}

// UpsertAsset ingests an asset by extracting artifacts, chunking, embedding, and persisting results.
func (e *Engine) UpsertAsset(ctx context.Context, ns model.Namespace, asset model.Asset) (model.UpsertResult, error) {
	var result model.UpsertResult
	if err := validateNamespace(ns); err != nil {
		return result, err
	}
	if err := asset.Validate(); err != nil {
		return result, err
	}

	prevVersion, exists, err := e.storage.AssetVersion(ctx, ns, asset.ID)
	if err != nil {
		return result, fmt.Errorf("asset version lookup: %w", err)
	}
	if exists && prevVersion == asset.Version {
		result.Version = asset.Version
		result.Skipped = true
		return result, nil
	}

	ex, ok := e.extractors.For(asset.Modality, asset.MIMEType)
	if !ok {
		return result, fmt.Errorf("no extractor registered for modality %s and mime %s", asset.Modality, asset.MIMEType)
	}

	if err := e.storage.UpsertAsset(ctx, ns, asset); err != nil {
		return result, fmt.Errorf("store asset: %w", err)
	}

	artifacts, err := ex.Extract(ctx, ns, asset)
	if err != nil {
		return result, fmt.Errorf("extract artifacts: %w", err)
	}

	if err := e.storage.ReplaceArtifacts(ctx, ns, asset.ID, artifacts); err != nil {
		return result, fmt.Errorf("store artifacts: %w", err)
	}

	chunkEmbeddings, err := e.buildChunkEmbeddings(ctx, artifacts)
	if err != nil {
		return result, err
	}

	if err := e.storage.ReplaceChunkEmbeddings(ctx, ns, asset.ID, chunkEmbeddings); err != nil {
		return result, fmt.Errorf("store chunk embeddings: %w", err)
	}

	result.Version = asset.Version
	result.Artifacts = len(artifacts)
	result.Chunks = len(chunkEmbeddings)
	return result, nil
}

// Retrieve performs vector search over a namespace using the embedder and storage index.
func (e *Engine) Retrieve(ctx context.Context, ns model.Namespace, req model.RetrievalRequest) (model.RetrievalResponse, error) {
	if err := validateNamespace(ns); err != nil {
		return model.RetrievalResponse{}, err
	}
	if strings.TrimSpace(req.Query) == "" {
		return model.RetrievalResponse{}, errors.New("query text is required")
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 10
	}

	embeddings, err := e.embedder.Embed(ctx, []embed.Input{{ID: "query", Text: req.Query}})
	if err != nil {
		return model.RetrievalResponse{}, fmt.Errorf("embed query: %w", err)
	}
	if len(embeddings) != 1 {
		return model.RetrievalResponse{}, fmt.Errorf("expected single query embedding, got %d", len(embeddings))
	}

	citations, err := e.storage.Search(ctx, ns, embeddings[0], req.Filter, limit)
	if err != nil {
		return model.RetrievalResponse{}, fmt.Errorf("search: %w", err)
	}

	return model.RetrievalResponse{Citations: citations}, nil
}

// Answer retrieves citations then delegates answer generation to the configured Answerer.
func (e *Engine) Answer(ctx context.Context, ns model.Namespace, req model.AnswerRequest) (model.Answer, error) {
	if e.answerer == nil {
		return model.Answer{}, errors.New("answerer is not configured")
	}
	retrieval, err := e.Retrieve(ctx, ns, model.RetrievalRequest{
		Query:  req.Question,
		Limit:  req.Limit,
		Filter: req.Filter,
	})
	if err != nil {
		return model.Answer{}, err
	}
	return e.answerer.Answer(ctx, ns, req.Question, retrieval.Citations)
}

func (e *Engine) buildChunkEmbeddings(ctx context.Context, artifacts []model.Artifact) ([]model.ChunkEmbedding, error) {
	var results []model.ChunkEmbedding
	for _, artifact := range artifacts {
		chunks, err := e.chunker.Chunk(ctx, artifact)
		if err != nil {
			return nil, fmt.Errorf("chunk artifact: %w", err)
		}
		if len(chunks) == 0 {
			continue
		}
		inputs := embed.InputsFromChunks(chunks)
		embeddings, err := e.embedder.Embed(ctx, inputs)
		if err != nil {
			return nil, fmt.Errorf("embed chunks: %w", err)
		}
		if len(embeddings) != len(chunks) {
			return nil, fmt.Errorf("embedder returned %d embeddings for %d chunks", len(embeddings), len(chunks))
		}
		for i := range chunks {
			results = append(results, model.ChunkEmbedding{
				Chunk:     chunks[i],
				Embedding: embeddings[i],
			})
		}
	}
	return results, nil
}

func validateNamespace(ns model.Namespace) error {
	if strings.TrimSpace(string(ns)) == "" {
		return errors.New("namespace is required")
	}
	return nil
}
