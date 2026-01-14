package model

import (
	"errors"
	"time"
)

// Namespace is the mandatory isolation boundary for every operation.
type Namespace string

// Modality captures the media class of an asset.
type Modality string

const (
	ModalityText  Modality = "text"
	ModalityImage Modality = "image"
	ModalityAudio Modality = "audio"
	ModalityVideo Modality = "video"
)

// ArtifactType identifies the type of derived text for an asset.
type ArtifactType string

const (
	ArtifactTypeText       ArtifactType = "text"
	ArtifactTypeTranscript ArtifactType = "transcript"
	ArtifactTypeCaption    ArtifactType = "caption"
	ArtifactTypeOCR        ArtifactType = "ocr"
	ArtifactTypeSummary    ArtifactType = "summary"
)

// Asset represents a raw reference to multimodal content.
type Asset struct {
	ID       string
	URI      string
	Modality Modality
	MIMEType string
	Version  string // deterministic hash/version supplied by the caller
	Labels   map[string]string
}

// Validate ensures an asset has the minimum required fields.
func (a Asset) Validate() error {
	if a.ID == "" {
		return errors.New("asset ID is required")
	}
	if a.URI == "" {
		return errors.New("asset URI is required")
	}
	if a.Modality == "" {
		return errors.New("asset modality is required")
	}
	if a.Version == "" {
		return errors.New("asset version is required")
	}
	return nil
}

// Source locates derived text back to the originating media.
type Source struct {
	Page      int
	Frame     int
	StartTime time.Duration
	EndTime   time.Duration
}

// Artifact is derived text such as a transcript, caption, OCR output, or summary.
type Artifact struct {
	AssetID string
	Type    ArtifactType
	Text    string
	Source  Source
	Labels  map[string]string
}

// ChunkPosition captures byte offsets for a derived chunk.
type ChunkPosition struct {
	Index int
	Start int
	End   int
}

// Chunk is an embed-ready unit of derived text.
type Chunk struct {
	ID           string
	AssetID      string
	ArtifactType ArtifactType
	Text         string
	Position     ChunkPosition
	Source       Source
	Labels       map[string]string
}

// Embedding holds a model-generated vector representation for text.
type Embedding struct {
	Vector []float32
	Model  string
}

// ChunkEmbedding couples chunk metadata with its embedding.
type ChunkEmbedding struct {
	Chunk     Chunk
	Embedding Embedding
}

// AssetRef is a lightweight reference for citations.
type AssetRef struct {
	ID  string
	URI string
}

// Citation is a retrieval result that preserves context back to the source asset.
type Citation struct {
	ChunkID      string
	Asset        AssetRef
	ArtifactType ArtifactType
	Text         string
	Source       Source
	Score        float64
	Labels       map[string]string
}

// MetadataFilter applies structured filters during retrieval.
type MetadataFilter map[string]string

// RetrievalRequest expresses a query over a namespace.
type RetrievalRequest struct {
	Query  string
	Limit  int
	Filter MetadataFilter
}

// RetrievalResponse returns ranked citations.
type RetrievalResponse struct {
	Citations []Citation
}

// AnswerRequest optionally wraps retrieval plus answer generation.
type AnswerRequest struct {
	Question string
	Limit    int
	Filter   MetadataFilter
}

// Answer is an LLM-generated response grounded with citations.
type Answer struct {
	Text      string
	Citations []Citation
}

// UpsertResult reports ingestion outcomes.
type UpsertResult struct {
	Version   string
	Artifacts int
	Chunks    int
	Skipped   bool
}
