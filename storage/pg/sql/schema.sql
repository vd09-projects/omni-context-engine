-- Extension for pgvector
CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE IF NOT EXISTS assets (
    namespace  TEXT NOT NULL,
    id         TEXT NOT NULL,
    uri        TEXT NOT NULL,
    modality   TEXT NOT NULL,
    mime_type  TEXT NOT NULL,
    version    TEXT NOT NULL,
    labels     JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (namespace, id)
);

CREATE TABLE IF NOT EXISTS artifacts (
    id            BIGSERIAL PRIMARY KEY,
    namespace     TEXT NOT NULL,
    asset_id      TEXT NOT NULL,
    artifact_type TEXT NOT NULL,
    text          TEXT NOT NULL,
    page          INTEGER NOT NULL DEFAULT 0,
    frame         INTEGER NOT NULL DEFAULT 0,
    start_ms      BIGINT NOT NULL DEFAULT 0,
    end_ms        BIGINT NOT NULL DEFAULT 0,
    labels        JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (namespace, asset_id) REFERENCES assets(namespace, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS artifacts_namespace_asset_idx ON artifacts (namespace, asset_id);

CREATE TABLE IF NOT EXISTS chunk_embeddings (
    chunk_id       TEXT PRIMARY KEY,
    namespace      TEXT NOT NULL,
    asset_id       TEXT NOT NULL,
    artifact_type  TEXT NOT NULL,
    chunk_text     TEXT NOT NULL,
    position_index INTEGER NOT NULL,
    position_start INTEGER NOT NULL,
    position_end   INTEGER NOT NULL,
    page           INTEGER NOT NULL DEFAULT 0,
    frame          INTEGER NOT NULL DEFAULT 0,
    start_ms       BIGINT NOT NULL DEFAULT 0,
    end_ms         BIGINT NOT NULL DEFAULT 0,
    labels         JSONB NOT NULL DEFAULT '{}'::jsonb,
    embedding      vector NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (namespace, asset_id) REFERENCES assets(namespace, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS chunk_embeddings_namespace_idx ON chunk_embeddings (namespace);
CREATE INDEX IF NOT EXISTS chunk_embeddings_namespace_asset_idx ON chunk_embeddings (namespace, asset_id);
-- Optional ivfflat index for cosine search (requires ANALYZE after populate)
CREATE INDEX IF NOT EXISTS chunk_embeddings_ivfflat_idx ON chunk_embeddings USING ivfflat (embedding vector_cosine_ops) WITH (lists = 100);
