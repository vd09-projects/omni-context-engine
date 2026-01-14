package pg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"

	"github.com/vd09-projects/omni-context-engine/model"
	"github.com/vd09-projects/omni-context-engine/storage"
	pgstore "github.com/vd09-projects/omni-context-engine/storage/pg/sqlc"
)

// Config configures the Postgres-backed storage layer.
type Config struct {
	Pool             *pgxpool.Pool
	VectorDimensions int // optional; sets vector.dimensions per session to enforce length
}

// Store implements storage.Storage using Postgres + pgvector with sqlc-generated queries.
type Store struct {
	pool *pgxpool.Pool
	dims int
}

var _ storage.Storage = (*Store)(nil)

// New creates a Store.
func New(cfg Config) (*Store, error) {
	if cfg.Pool == nil {
		return nil, errors.New("pg pool is required")
	}
	return &Store{pool: cfg.Pool, dims: cfg.VectorDimensions}, nil
}

// AssetVersion returns the stored version hash for the asset in the namespace.
func (s *Store) AssetVersion(ctx context.Context, ns model.Namespace, assetID string) (string, bool, error) {
	q := pgstore.New(s.pool)
	version, err := q.GetAssetVersion(ctx, pgstore.GetAssetVersionParams{
		Namespace: string(ns),
		ID:        assetID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return version, true, nil
}

// UpsertAsset inserts or updates asset metadata scoped to namespace.
func (s *Store) UpsertAsset(ctx context.Context, ns model.Namespace, asset model.Asset) error {
	q := pgstore.New(s.pool)
	labels, err := encodeLabels(asset.Labels)
	if err != nil {
		return fmt.Errorf("encode labels: %w", err)
	}
	return q.UpsertAsset(ctx, pgstore.UpsertAssetParams{
		Namespace: string(ns),
		ID:        asset.ID,
		Uri:       asset.URI,
		Modality:  string(asset.Modality),
		MimeType:  asset.MIMEType,
		Version:   asset.Version,
		Labels:    labels,
	})
}

// ReplaceArtifacts deletes existing artifacts for the asset then inserts the provided set.
func (s *Store) ReplaceArtifacts(ctx context.Context, ns model.Namespace, assetID string, artifacts []model.Artifact) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	q := pgstore.New(tx)
	if err := q.DeleteArtifacts(ctx, pgstore.DeleteArtifactsParams{
		Namespace: string(ns),
		AssetID:   assetID,
	}); err != nil {
		return err
	}

	for _, art := range artifacts {
		labels, err := encodeLabels(art.Labels)
		if err != nil {
			return fmt.Errorf("encode artifact labels: %w", err)
		}
		if err := q.InsertArtifact(ctx, pgstore.InsertArtifactParams{
			Namespace:    string(ns),
			AssetID:      assetID,
			ArtifactType: string(art.Type),
			Text:         art.Text,
			Page:         int32(art.Source.Page),
			Frame:        int32(art.Source.Frame),
			StartMs:      art.Source.StartTime.Milliseconds(),
			EndMs:        art.Source.EndTime.Milliseconds(),
			Labels:       labels,
		}); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

// ReplaceChunkEmbeddings deletes existing chunk embeddings for the asset then inserts the provided set.
func (s *Store) ReplaceChunkEmbeddings(ctx context.Context, ns model.Namespace, assetID string, chunks []model.ChunkEmbedding) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := s.setVectorDimensions(ctx, tx); err != nil {
		return fmt.Errorf("set vector dimensions: %w", err)
	}

	q := pgstore.New(tx)
	if err := q.DeleteChunkEmbeddings(ctx, pgstore.DeleteChunkEmbeddingsParams{
		Namespace: string(ns),
		AssetID:   assetID,
	}); err != nil {
		return err
	}

	for _, ce := range chunks {
		labels, err := encodeLabels(ce.Chunk.Labels)
		if err != nil {
			return fmt.Errorf("encode chunk labels: %w", err)
		}
		vec := pgvector.NewVector(ce.Embedding.Vector)
		if err := q.InsertChunkEmbedding(ctx, pgstore.InsertChunkEmbeddingParams{
			ChunkID:       ce.Chunk.ID,
			Namespace:     string(ns),
			AssetID:       ce.Chunk.AssetID,
			ArtifactType:  string(ce.Chunk.ArtifactType),
			ChunkText:     ce.Chunk.Text,
			PositionIndex: int32(ce.Chunk.Position.Index),
			PositionStart: int32(ce.Chunk.Position.Start),
			PositionEnd:   int32(ce.Chunk.Position.End),
			Page:          int32(ce.Chunk.Source.Page),
			Frame:         int32(ce.Chunk.Source.Frame),
			StartMs:       ce.Chunk.Source.StartTime.Milliseconds(),
			EndMs:         ce.Chunk.Source.EndTime.Milliseconds(),
			Labels:        labels,
			Embedding:     vec,
		}); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

// Search performs vector search within the namespace with optional metadata filter.
func (s *Store) Search(ctx context.Context, ns model.Namespace, query model.Embedding, filter model.MetadataFilter, limit int) ([]model.Citation, error) {
	if limit <= 0 {
		return nil, errors.New("limit must be positive")
	}

	filterJSON, err := metadataFilterJSON(filter)
	if err != nil {
		return nil, err
	}

	q := pgstore.New(s.pool)
	results, err := q.Search(ctx, pgstore.SearchParams{
		Namespace: string(ns),
		Column2:   filterJSON,
		Column3:   pgvector.NewVector(query.Vector),
		Limit:     int32(limit),
	})
	if err != nil {
		return nil, err
	}

	citations := make([]model.Citation, 0, len(results))
	for _, r := range results {
		labels, err := decodeLabels(r.Labels)
		if err != nil {
			return nil, fmt.Errorf("decode labels: %w", err)
		}
		citations = append(citations, model.Citation{
			ChunkID:      r.ChunkID,
			Asset:        model.AssetRef{ID: r.AssetID, URI: r.Uri},
			ArtifactType: model.ArtifactType(r.ArtifactType),
			Text:         r.ChunkText,
			Source: model.Source{
				Page:      int(r.Page),
				Frame:     int(r.Frame),
				StartTime: time.Duration(r.StartMs) * time.Millisecond,
				EndTime:   time.Duration(r.EndMs) * time.Millisecond,
			},
			Score:  float64(r.Score),
			Labels: labels,
		})
	}
	return citations, nil
}

func (s *Store) setVectorDimensions(ctx context.Context, tx pgx.Tx) error {
	if s.dims <= 0 {
		return nil
	}
	_, err := tx.Exec(ctx, "SET LOCAL vector.dimensions = $1", s.dims)
	return err
}

func encodeLabels(labels map[string]string) ([]byte, error) {
	if len(labels) == 0 {
		return []byte(`{}`), nil
	}
	return json.Marshal(labels)
}

func decodeLabels(raw []byte) (map[string]string, error) {
	if len(raw) == 0 {
		return map[string]string{}, nil
	}
	var out map[string]string
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func metadataFilterJSON(filter model.MetadataFilter) ([]byte, error) {
	if len(filter) == 0 {
		return nil, nil
	}
	return json.Marshal(filter)
}
