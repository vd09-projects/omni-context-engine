package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/vd09-projects/omni-context-engine/chunker"
	"github.com/vd09-projects/omni-context-engine/embed"
	"github.com/vd09-projects/omni-context-engine/engine"
	"github.com/vd09-projects/omni-context-engine/extractor"
	"github.com/vd09-projects/omni-context-engine/model"
	"github.com/vd09-projects/omni-context-engine/storage"
)

// firstChunkAnswerer is a minimal Answerer that returns the top citation text as the answer.
type firstChunkAnswerer struct{}

func (a firstChunkAnswerer) Answer(_ context.Context, _ model.Namespace, _ string, citations []model.Citation) (model.Answer, error) {
	if len(citations) == 0 {
		return model.Answer{Text: "no supporting context found"}, nil
	}
	return model.Answer{
		Text:      citations[0].Text,
		Citations: citations,
	}, nil
}

func main() {
	ctx := context.Background()
	ns := model.Namespace("demo")

	// Build engine with in-memory storage and hash embeddings to keep the demo self contained.
	reg := extractor.NewRegistry()
	reg.Register(model.ModalityText, "text/plain", extractor.TextFileExtractor{})

	eng, err := engine.New(engine.Config{
		Extractors: reg,
		Chunker:    chunker.FixedSizeChunker{MaxRunes: 400},
		Embedder:   embed.HashEmbedder{Dim: 128},
		Storage:    storage.NewMemory(),
		Answerer:   firstChunkAnswerer{},
	})
	if err != nil {
		log.Fatalf("engine init: %v", err)
	}

	assets, err := writeSampleAssets()
	if err != nil {
		log.Fatalf("write sample assets: %v", err)
	}

	for _, asset := range assets {
		res, err := eng.UpsertAsset(ctx, ns, asset)
		if err != nil {
			log.Fatalf("upsert %s: %v", asset.ID, err)
		}
		log.Printf("ingested asset=%s artifacts=%d chunks=%d skipped=%v", asset.ID, res.Artifacts, res.Chunks, res.Skipped)
	}

	question := "What is the refund policy?"
	ans, err := eng.Answer(ctx, ns, model.AnswerRequest{
		Question: question,
		Limit:    3,
	})
	if err != nil {
		log.Fatalf("answer: %v", err)
	}

	fmt.Printf("\nQ: %s\nA: %s\n\nCitations:\n", question, ans.Text)
	for i, c := range ans.Citations {
		fmt.Printf("  %d) [%s] %s (score=%.3f)\n", i+1, c.Asset.ID, c.Text, c.Score)
	}
}

// writeSampleAssets creates lightweight text files that mimic a tiny knowledge base.
func writeSampleAssets() ([]model.Asset, error) {
	dir, err := os.MkdirTemp("", "omni-context-demo-*")
	if err != nil {
		return nil, err
	}

	data := []struct {
		id   string
		name string
		text string
	}{
		{
			id:   "policy",
			name: "refund_policy.txt",
			text: "Refunds are available within 30 days of purchase if the product is undamaged. Contact support with your receipt.",
		},
		{
			id:   "warranty",
			name: "warranty.txt",
			text: "Our devices include a one-year limited warranty covering manufacturing defects. Accidental damage is not covered.",
		},
	}

	var assets []model.Asset
	for _, item := range data {
		path := filepath.Join(dir, item.name)
		if err := os.WriteFile(path, []byte(item.text), 0o600); err != nil {
			return nil, err
		}
		assets = append(assets, model.Asset{
			ID:       item.id,
			URI:      "file://" + path,
			Modality: model.ModalityText,
			MIMEType: "text/plain",
			Version:  "v1",
		})
	}
	return assets, nil
}
