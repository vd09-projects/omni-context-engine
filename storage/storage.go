package storage

import (
	"context"

	"github.com/vd09-projects/omni-context-engine/model"
)

// Storage abstracts persistence for assets, artifacts, chunks, and vector search.
type Storage interface {
	// AssetVersion returns the previously stored version hash for the asset within the namespace.
	AssetVersion(ctx context.Context, ns model.Namespace, assetID string) (version string, exists bool, err error)
	// UpsertAsset stores or updates asset metadata for the given namespace.
	UpsertAsset(ctx context.Context, ns model.Namespace, asset model.Asset) error
	// ReplaceArtifacts replaces all derived artifacts for an asset in the namespace.
	ReplaceArtifacts(ctx context.Context, ns model.Namespace, assetID string, artifacts []model.Artifact) error
	// ReplaceChunkEmbeddings replaces all chunk embeddings for an asset in the namespace.
	ReplaceChunkEmbeddings(ctx context.Context, ns model.Namespace, assetID string, chunks []model.ChunkEmbedding) error
	// Search performs a vector search using the query embedding and metadata filters.
	Search(ctx context.Context, ns model.Namespace, query model.Embedding, filter model.MetadataFilter, limit int) ([]model.Citation, error)
}
