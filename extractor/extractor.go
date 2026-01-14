package extractor

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/vd09-projects/omni-context-engine/model"
)

// Extractor turns a raw asset reference into derived textual artifacts.
type Extractor interface {
	Extract(ctx context.Context, ns model.Namespace, asset model.Asset) ([]model.Artifact, error)
}

// Resolver locates the correct extractor for a given modality and mime type.
type Resolver interface {
	For(modality model.Modality, mimeType string) (Extractor, bool)
}

// Registry is a simple in-memory resolver for extractors.
type Registry struct {
	entries map[string]Extractor
}

// NewRegistry builds an empty extractor registry.
func NewRegistry() *Registry {
	return &Registry{entries: map[string]Extractor{}}
}

// Register associates an extractor with a modality and mime type combination.
func (r *Registry) Register(modality model.Modality, mimeType string, ex Extractor) {
	if r.entries == nil {
		r.entries = map[string]Extractor{}
	}
	r.entries[key(modality, mimeType)] = ex
}

// For returns the extractor registered for the modality and mime type.
func (r *Registry) For(modality model.Modality, mimeType string) (Extractor, bool) {
	if r == nil {
		return nil, false
	}
	ex, ok := r.entries[key(modality, mimeType)]
	return ex, ok
}

func key(modality model.Modality, mimeType string) string {
	return fmt.Sprintf("%s:%s", modality, mimeType)
}

// TextFileExtractor reads UTF-8 text from a local file path derived from the asset URI.
// It is intended as a reference extractor for text modalities.
type TextFileExtractor struct {
	// MaxBytes limits how much of the file is read (0 = no limit).
	MaxBytes int64
}

// Extract implements Extractor.
func (t TextFileExtractor) Extract(_ context.Context, _ model.Namespace, asset model.Asset) ([]model.Artifact, error) {
	if asset.Modality != model.ModalityText {
		return nil, fmt.Errorf("text file extractor only supports text modality, got %s", asset.Modality)
	}
	path := strings.TrimPrefix(asset.URI, "file://")
	path = filepath.Clean(path)

	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open asset file: %w", err)
	}
	defer f.Close()

	var reader io.Reader = f
	if t.MaxBytes > 0 {
		reader = io.LimitReader(f, t.MaxBytes)
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("read asset file: %w", err)
	}

	text := strings.TrimSpace(string(data))
	if text == "" {
		return nil, nil
	}

	artifact := model.Artifact{
		AssetID: asset.ID,
		Type:    model.ArtifactTypeText,
		Text:    text,
		Source:  model.Source{},
		Labels:  asset.Labels,
	}
	return []model.Artifact{artifact}, nil
}
