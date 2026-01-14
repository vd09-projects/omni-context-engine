-- name: GetAssetVersion :one
SELECT version FROM assets WHERE namespace = $1 AND id = $2;

-- name: UpsertAsset :exec
INSERT INTO assets (namespace, id, uri, modality, mime_type, version, labels, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, now())
ON CONFLICT (namespace, id) DO UPDATE SET
    uri = EXCLUDED.uri,
    modality = EXCLUDED.modality,
    mime_type = EXCLUDED.mime_type,
    version = EXCLUDED.version,
    labels = EXCLUDED.labels,
    updated_at = now();

-- name: DeleteArtifacts :exec
DELETE FROM artifacts WHERE namespace = $1 AND asset_id = $2;

-- name: InsertArtifact :exec
INSERT INTO artifacts (namespace, asset_id, artifact_type, text, page, frame, start_ms, end_ms, labels)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: DeleteChunkEmbeddings :exec
DELETE FROM chunk_embeddings WHERE namespace = $1 AND asset_id = $2;

-- name: InsertChunkEmbedding :exec
INSERT INTO chunk_embeddings (
    chunk_id,
    namespace,
    asset_id,
    artifact_type,
    chunk_text,
    position_index,
    position_start,
    position_end,
    page,
    frame,
    start_ms,
    end_ms,
    labels,
    embedding
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14);

-- name: Search :many
SELECT
    ce.chunk_id,
    ce.asset_id,
    a.uri,
    ce.artifact_type,
    ce.chunk_text,
    ce.page,
    ce.frame,
    ce.start_ms,
    ce.end_ms,
    ce.labels,
    1::float8 - (ce.embedding <=> $3::vector)::float8 AS score
FROM chunk_embeddings ce
JOIN assets a
  ON a.namespace = ce.namespace
 AND a.id = ce.asset_id
WHERE ce.namespace = $1
  AND ($2::jsonb IS NULL OR ce.labels @> $2::jsonb)
ORDER BY ce.embedding <=> $3::vector
LIMIT $4;
