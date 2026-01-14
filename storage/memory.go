package storage

import (
	"context"
	"errors"
	"math"
	"sort"
	"sync"

	"github.com/vd09-projects/omni-context-engine/model"
)

// Memory is an in-memory implementation of Storage. It is intended for tests and prototyping.
type Memory struct {
	mu         sync.RWMutex
	namespaces map[model.Namespace]*namespaceStore
}

type namespaceStore struct {
	assets    map[string]model.Asset
	artifacts map[string][]model.Artifact
	chunks    map[string][]model.ChunkEmbedding
}

// NewMemory creates an empty Memory store.
func NewMemory() *Memory {
	return &Memory{
		namespaces: map[model.Namespace]*namespaceStore{},
	}
}

// AssetVersion returns the version hash for an asset within a namespace.
func (m *Memory) AssetVersion(_ context.Context, ns model.Namespace, assetID string) (string, bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	nsStore, ok := m.namespaces[ns]
	if !ok {
		return "", false, nil
	}
	asset, exists := nsStore.assets[assetID]
	if !exists {
		return "", false, nil
	}
	return asset.Version, true, nil
}

// UpsertAsset stores or updates the asset metadata.
func (m *Memory) UpsertAsset(_ context.Context, ns model.Namespace, asset model.Asset) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	nsStore := m.ensureNamespace(ns)
	if nsStore.assets == nil {
		nsStore.assets = map[string]model.Asset{}
	}
	nsStore.assets[asset.ID] = asset
	return nil
}

// ReplaceArtifacts replaces all derived artifacts for the asset.
func (m *Memory) ReplaceArtifacts(_ context.Context, ns model.Namespace, assetID string, artifacts []model.Artifact) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	nsStore := m.ensureNamespace(ns)
	if nsStore.artifacts == nil {
		nsStore.artifacts = map[string][]model.Artifact{}
	}
	nsStore.artifacts[assetID] = cloneArtifacts(artifacts)
	return nil
}

// ReplaceChunkEmbeddings replaces all chunk embeddings for the asset.
func (m *Memory) ReplaceChunkEmbeddings(_ context.Context, ns model.Namespace, assetID string, chunks []model.ChunkEmbedding) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	nsStore := m.ensureNamespace(ns)
	if nsStore.chunks == nil {
		nsStore.chunks = map[string][]model.ChunkEmbedding{}
	}
	nsStore.chunks[assetID] = cloneChunkEmbeddings(chunks)
	return nil
}

// Search performs cosine similarity search within the namespace.
func (m *Memory) Search(_ context.Context, ns model.Namespace, query model.Embedding, filter model.MetadataFilter, limit int) ([]model.Citation, error) {
	if limit <= 0 {
		return nil, errors.New("limit must be positive")
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	nsStore, ok := m.namespaces[ns]
	if !ok {
		return nil, nil
	}

	var results []model.Citation
	for assetID, chunkList := range nsStore.chunks {
		asset := nsStore.assets[assetID]
		for _, ce := range chunkList {
			if !matchFilter(ce.Chunk.Labels, filter) {
				continue
			}
			score := cosine(query.Vector, ce.Embedding.Vector)
			results = append(results, model.Citation{
				ChunkID:      ce.Chunk.ID,
				Asset:        model.AssetRef{ID: ce.Chunk.AssetID, URI: asset.URI},
				ArtifactType: ce.Chunk.ArtifactType,
				Text:         ce.Chunk.Text,
				Source:       ce.Chunk.Source,
				Score:        score,
				Labels:       ce.Chunk.Labels,
			})
		}
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].Score == results[j].Score {
			return results[i].ChunkID < results[j].ChunkID
		}
		return results[i].Score > results[j].Score
	})

	if len(results) > limit {
		results = results[:limit]
	}
	return results, nil
}

func (m *Memory) ensureNamespace(ns model.Namespace) *namespaceStore {
	if m.namespaces == nil {
		m.namespaces = map[model.Namespace]*namespaceStore{}
	}
	store, ok := m.namespaces[ns]
	if !ok {
		store = &namespaceStore{
			assets:    map[string]model.Asset{},
			artifacts: map[string][]model.Artifact{},
			chunks:    map[string][]model.ChunkEmbedding{},
		}
		m.namespaces[ns] = store
	}
	return store
}

func matchFilter(labels map[string]string, filter model.MetadataFilter) bool {
	if len(filter) == 0 {
		return true
	}
	for k, v := range filter {
		if labels == nil {
			return false
		}
		if labels[k] != v {
			return false
		}
	}
	return true
}

func cosine(a, b []float32) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	if len(a) != len(b) {
		// best-effort: compute on min length
		min := len(a)
		if len(b) < min {
			min = len(b)
		}
		a = a[:min]
		b = b[:min]
	}
	var dot float64
	var normA float64
	var normB float64
	for i := range a {
		dot += float64(a[i] * b[i])
		normA += float64(a[i] * a[i])
		normB += float64(b[i] * b[i])
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / (math.Sqrt(normA) * math.Sqrt(normB))
}

func cloneArtifacts(in []model.Artifact) []model.Artifact {
	out := make([]model.Artifact, len(in))
	copy(out, in)
	return out
}

func cloneChunkEmbeddings(in []model.ChunkEmbedding) []model.ChunkEmbedding {
	out := make([]model.ChunkEmbedding, len(in))
	for i := range in {
		ce := in[i]
		ce.Embedding.Vector = cloneVec(ce.Embedding.Vector)
		out[i] = ce
	}
	return out
}

func cloneVec(in []float32) []float32 {
	out := make([]float32, len(in))
	copy(out, in)
	return out
}
