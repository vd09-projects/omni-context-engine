package chunker

import (
	"context"
	"fmt"
	"strings"

	"github.com/vd09-projects/omni-context-engine/model"
)

// Chunker splits derived text into embed-ready units.
type Chunker interface {
	Chunk(ctx context.Context, artifact model.Artifact) ([]model.Chunk, error)
}

// FixedSizeChunker splits artifacts into fixed-size rune windows with optional overlap.
// This reference implementation is deterministic and keeps byte offsets for citation.
type FixedSizeChunker struct {
	// MaxRunes controls the maximum rune count per chunk (defaults to 800).
	MaxRunes int
	// Overlap sets how many runes to overlap between consecutive chunks (defaults to 0).
	Overlap int
}

// Chunk implements Chunker.
func (c FixedSizeChunker) Chunk(_ context.Context, artifact model.Artifact) ([]model.Chunk, error) {
	max := c.MaxRunes
	if max <= 0 {
		max = 800
	}
	overlap := c.Overlap
	if overlap < 0 {
		overlap = 0
	}

	text := strings.TrimSpace(artifact.Text)
	if text == "" {
		return nil, nil
	}

	runes := []rune(text)
	var chunks []model.Chunk
	startRune := 0
	chunkIndex := 0

	for startRune < len(runes) {
		endRune := startRune + max
		if endRune > len(runes) {
			endRune = len(runes)
		}
		chunkRunes := runes[startRune:endRune]
		chunkText := strings.TrimSpace(string(chunkRunes))
		if chunkText != "" {
			startByte := len([]byte(string(runes[:startRune])))
			endByte := len([]byte(string(runes[:endRune])))
			chunks = append(chunks, model.Chunk{
				ID:           fmt.Sprintf("%s:%s:%d", artifact.AssetID, artifact.Type, chunkIndex),
				AssetID:      artifact.AssetID,
				ArtifactType: artifact.Type,
				Text:         chunkText,
				Position: model.ChunkPosition{
					Index: chunkIndex,
					Start: startByte,
					End:   endByte,
				},
				Source: artifact.Source,
				Labels: artifact.Labels,
			})
			chunkIndex++
		}
		if endRune == len(runes) {
			break
		}
		startRune = endRune - overlap
		if startRune < 0 {
			startRune = 0
		}
	}
	return chunks, nil
}
