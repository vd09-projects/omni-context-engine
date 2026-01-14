package embed

import (
	"context"
	"errors"
	"hash/fnv"
	"math"
	"strings"

	"github.com/vd09-projects/omni-context-engine/model"
)

// Input holds the text payload for embedding.
type Input struct {
	ID     string
	Text   string
	Labels map[string]string
}

// Embedder generates text embeddings.
type Embedder interface {
	Embed(ctx context.Context, inputs []Input) ([]model.Embedding, error)
	Dimensions() int
	Name() string
}

// HashEmbedder is a lightweight, deterministic embedder suitable for tests and local demos.
// It buckets lowercased tokens into a fixed-length vector using FNV hashing.
type HashEmbedder struct {
	// Dim controls embedding length (defaults to 128).
	Dim int
	// ModelName overrides the reported model name.
	ModelName string
}

// Name returns the configured model name or a default.
func (h HashEmbedder) Name() string {
	if h.ModelName != "" {
		return h.ModelName
	}
	return "hash-embedder"
}

// Dimensions returns the configured dimension or a sensible default.
func (h HashEmbedder) Dimensions() int {
	if h.Dim > 0 {
		return h.Dim
	}
	return 128
}

// Embed deterministically hashes tokens into a normalized vector.
func (h HashEmbedder) Embed(_ context.Context, inputs []Input) ([]model.Embedding, error) {
	dim := h.Dimensions()
	if dim <= 0 {
		return nil, errors.New("dimensions must be positive")
	}

	out := make([]model.Embedding, 0, len(inputs))
	for _, in := range inputs {
		vec := make([]float32, dim)
		words := strings.Fields(strings.ToLower(in.Text))
		for _, w := range words {
			hash := fnv.New32a()
			_, _ = hash.Write([]byte(w))
			idx := int(hash.Sum32() % uint32(dim))
			vec[idx] += 1.0
		}
		normalize(vec)
		out = append(out, model.Embedding{
			Vector: vec,
			Model:  h.Name(),
		})
	}
	return out, nil
}

func normalize(vec []float32) {
	var sum float64
	for _, v := range vec {
		sum += float64(v * v)
	}
	if sum == 0 {
		return
	}
	norm := float32(1.0 / math.Sqrt(sum))
	for i := range vec {
		vec[i] *= norm
	}
}

// InputsFromChunks converts chunks into embedding inputs while preserving IDs.
func InputsFromChunks(chunks []model.Chunk) []Input {
	out := make([]Input, 0, len(chunks))
	for _, chunk := range chunks {
		out = append(out, Input{
			ID:     chunk.ID,
			Text:   chunk.Text,
			Labels: chunk.Labels,
		})
	}
	return out
}
