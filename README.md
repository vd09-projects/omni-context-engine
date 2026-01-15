# omni-context-engine

Reusable Go library for multimodal knowledge ingestion, indexing, and retrieval. The engine is library-first (no hard dependency on HTTP) and enforces namespace isolation for multi-tenant safety.

## Core responsibilities
- Upsert assets by modality (text, image, audio, video) using pluggable extractors.
- Produce derived artifacts (OCR, transcript, captions, summaries), chunk them, embed text, and store embeddings plus metadata.
- Retrieve ranked citations via vector search with metadata filters.
- Optionally generate grounded answers on top of retrieval.

## Package boundaries
- `model`: domain concepts (Asset, Artifact, Chunk, Citation, Namespace, filters, requests/responses).
- `extractor`: interface and registry for modality/mime-specific extractors.
- `chunker`: chunking interface over derived artifacts.
- `embed`: embedding interface and chunk-to-input helper.
- `storage`: persistence + vector search interface.
- `engine`: orchestrator exposing `UpsertAsset`, `Retrieve`, and `Answer`.

Reference implementations (for local/testing):
- `extractor.TextFileExtractor`: reads UTF-8 text from a local file path.
- `chunker.FixedSizeChunker`: rune-window chunker with optional overlap.
- `embed.HashEmbedder`: deterministic hash-based embeddings (no external model).
- `storage.Memory`: in-memory store with cosine similarity search.
- `storage/pg`: Postgres + pgvector implementation generated via `sqlc` (see `sqlc.yaml`).

## Ingestion pipeline
1) Check namespace + asset metadata (ID, URI, modality, version).
2) Compare version via `Storage.AssetVersion` to skip unchanged assets.
3) Resolve an extractor for modality/mime and produce artifacts.
4) Chunk each artifact and embed the chunks.
5) Persist asset metadata, artifacts, and chunk embeddings using the `Storage` interface.

## Retrieval & answering
- `Retrieve` embeds the query text, performs vector search with optional metadata filters, and returns citations with source context (page/frame/timestamps).
- `Answer` reuses retrieval then delegates to a pluggable `Answerer` for LLM-generated responses.

## Usage sketch
```go
cfg := engine.Config{
    Extractors: extractor.NewRegistry(),
    Chunker:    chunker.FixedSizeChunker{MaxRunes: 800},
    Embedder:   embed.HashEmbedder{Dim: 128},
    Storage:    storage.NewMemory(),               // swap for pgvector-backed impl
    Answerer:   myAnswerer,                        // optional
}
cfg.Extractors.Register(model.ModalityText, "text/plain", extractor.TextFileExtractor{})
eng, _ := engine.New(cfg)

asset := model.Asset{ID: "doc-1", URI: "file:///tmp/doc.txt", Modality: model.ModalityText, MIMEType: "text/plain", Version: "sha256:abcd"}
_, _ = eng.UpsertAsset(ctx, "customer-a", asset)

resp, _ := eng.Retrieve(ctx, "customer-a", model.RetrievalRequest{Query: "refund policy", Limit: 5})
```

### Using Postgres storage (sqlc + pgvector)
- See `sqlc.yaml`, `storage/pg/sql/schema.sql`, and `storage/pg/sql/queries.sql` for schema and generated queries.
- Register pgvector types on your pgx pool (e.g., `config.AfterConnect = pgvector.Register`) and ensure the `vector` extension is installed.
- Construct the store with a shared `pgxpool.Pool`:
```go
pgStore, _ := pg.New(pg.Config{Pool: pool, VectorDimensions: 128}) // set to embedder dimensions
cfg.Storage = pgStore
```

### Demo client
- Run `go run ./cmd/demo` for an end-to-end ingest + answer example using in-memory storage, hash embeddings, and sample text assets written to a temp dir. It inserts two small documents (refund policy and warranty) and answers a sample question using the top citation text.
- Run `go run ./cmd/dataset-demo -data-dir /path/to/texts -question "your question"` to ingest a larger directory of `.txt/.md` files (downloaded from Kaggle/HuggingFace or your own docs) or fall back to a richer built-in synthetic dataset if no path is provided. Prints combined citation text as an answer with top matches.

This repository intentionally avoids concrete implementations to keep the core API clean and embeddable. Plug in your preferred extractors, embedders, and storage adapters to fit your environment.
