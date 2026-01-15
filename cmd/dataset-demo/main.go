package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/vd09-projects/omni-context-engine/chunker"
	"github.com/vd09-projects/omni-context-engine/embed"
	"github.com/vd09-projects/omni-context-engine/engine"
	"github.com/vd09-projects/omni-context-engine/extractor"
	"github.com/vd09-projects/omni-context-engine/model"
	"github.com/vd09-projects/omni-context-engine/storage"
)

// concatAnswerer concatenates top citation texts as a simple grounded answer.
type concatAnswerer struct{}

func (a concatAnswerer) Answer(_ context.Context, _ model.Namespace, _ string, citations []model.Citation) (model.Answer, error) {
	if len(citations) == 0 {
		return model.Answer{Text: "no supporting context found"}, nil
	}
	var parts []string
	for _, c := range citations {
		parts = append(parts, c.Text)
	}
	return model.Answer{
		Text:      strings.Join(parts, "\n\n"),
		Citations: citations,
	}, nil
}

func main() {
	var (
		dataDir   string
		namespace string
		question  string
		top       int
	)

	flag.StringVar(&dataDir, "data-dir", "", "directory containing .txt/.md files (download HF/Kaggle locally first)")
	flag.StringVar(&namespace, "namespace", "demo-dataset", "namespace for ingestion/retrieval")
	flag.StringVar(&question, "question", "What policies and guarantees are offered?", "question to ask the dataset")
	flag.IntVar(&top, "top", 5, "number of citations to return")
	flag.Parse()

	ctx := context.Background()
	ns := model.Namespace(namespace)

	reg := extractor.NewRegistry()
	reg.Register(model.ModalityText, "text/plain", extractor.TextFileExtractor{})
	reg.Register(model.ModalityText, "text/markdown", extractor.TextFileExtractor{})

	eng, err := engine.New(engine.Config{
		Extractors: reg,
		Chunker:    chunker.FixedSizeChunker{MaxRunes: 600, Overlap: 80},
		Embedder:   embed.HashEmbedder{Dim: 256},
		Storage:    storage.NewMemory(),
		Answerer:   concatAnswerer{},
	})
	if err != nil {
		log.Fatalf("engine init: %v", err)
	}

	assets, err := loadAssets(dataDir)
	if err != nil {
		log.Fatalf("load assets: %v", err)
	}
	log.Printf("prepared %d assets for ingestion", len(assets))

	for _, asset := range assets {
		res, err := eng.UpsertAsset(ctx, ns, asset)
		if err != nil {
			log.Fatalf("upsert %s: %v", asset.ID, err)
		}
		log.Printf("ingested asset=%s artifacts=%d chunks=%d skipped=%v", asset.ID, res.Artifacts, res.Chunks, res.Skipped)
	}

	ans, err := eng.Answer(ctx, ns, model.AnswerRequest{
		Question: question,
		Limit:    top,
	})
	if err != nil {
		log.Fatalf("answer: %v", err)
	}

	fmt.Printf("\nQ: %s\n\nA:\n%s\n\nCitations:\n", question, ans.Text)
	for i, c := range ans.Citations {
		fmt.Printf("  %d) [%s] %s (score=%.3f)\n", i+1, c.Asset.ID, snippet(c.Text), c.Score)
	}
}

// loadAssets reads text/markdown files from dataDir or writes a richer built-in dataset if empty.
// Asset.Version is computed from a SHA-256 hash of the file content.
func loadAssets(dataDir string) ([]model.Asset, error) {
	if strings.TrimSpace(dataDir) == "" {
		return writeBuiltInDataset()
	}

	var assets []model.Asset
	err := filepath.WalkDir(dataDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".txt" && ext != ".md" && ext != ".markdown" {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		assets = append(assets, model.Asset{
			ID:       strings.TrimSuffix(d.Name(), ext),
			URI:      "file://" + path,
			Modality: model.ModalityText,
			MIMEType: mimeForExt(ext),
			Version:  hashContent(content),
			Labels:   map[string]string{"source": "local"},
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(assets) == 0 {
		return nil, fmt.Errorf("no supported files found in %s", dataDir)
	}
	return assets, nil
}

func mimeForExt(ext string) string {
	switch ext {
	case ".md", ".markdown":
		return "text/markdown"
	default:
		return "text/plain"
	}
}

func hashContent(b []byte) string {
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// writeBuiltInDataset produces a small but richer synthetic dataset spanning policies, products, and FAQs.
func writeBuiltInDataset() ([]model.Asset, error) {
	dir, err := os.MkdirTemp("", "omni-context-dataset-*")
	if err != nil {
		return nil, err
	}

	entries := []struct {
		id    string
		name  string
		text  string
		label string
	}{
		{
			id:    "refund-policy",
			name:  "refund_policy.txt",
			label: "policy",
			text:  "Refunds are available within 30 days for undamaged products. Digital goods are refundable only if unused. Contact support with your receipt and order ID.",
		},
		{
			id:    "warranty",
			name:  "warranty.txt",
			label: "policy",
			text:  "Hardware ships with a one-year limited warranty covering manufacturing defects. Extended protection plans can be purchased within 60 days of delivery.",
		},
		{
			id:    "shipping",
			name:  "shipping.txt",
			label: "policy",
			text:  "Standard shipping takes 5-7 business days. Expedited options are available at checkout. Tracking numbers are issued when orders leave the warehouse.",
		},
		{
			id:    "product-alpha",
			name:  "product_alpha.txt",
			label: "product",
			text:  "Product Alpha is a portable sensor with Bluetooth connectivity, 12-hour battery life, and IP67 water resistance. Ideal for outdoor data logging.",
		},
		{
			id:    "product-beta",
			name:  "product_beta.txt",
			label: "product",
			text:  "Product Beta is a desktop gateway with dual Ethernet ports, edge compute module, and built-in device management for up to 200 endpoints.",
		},
		{
			id:    "integration-guide",
			name:  "integration.md",
			label: "docs",
			text: `# Integration Guide

To send data, POST JSON payloads to /v1/events with an API key. Responses include an event_id for tracing. Use exponential backoff on HTTP 429 responses.`,
		},
		{
			id:    "faq",
			name:  "faq.md",
			label: "faq",
			text: `## Frequently Asked Questions

Q: How do I reset my device?
A: Hold the reset button for 10 seconds until the LED blinks green.

Q: Do you support on-prem deployments?
A: Yes, contact sales for a private cluster license.`,
		},
	}

	var assets []model.Asset
	for _, e := range entries {
		path := filepath.Join(dir, e.name)
		if err := os.WriteFile(path, []byte(e.text), 0o600); err != nil {
			return nil, err
		}
		assets = append(assets, model.Asset{
			ID:       e.id,
			URI:      "file://" + path,
			Modality: model.ModalityText,
			MIMEType: mimeForExt(filepath.Ext(e.name)),
			Version:  hashContent([]byte(e.text)),
			Labels:   map[string]string{"category": e.label, "source": "synthetic"},
		})
	}
	return assets, nil
}

func snippet(text string) string {
	const max = 96
	t := strings.TrimSpace(text)
	if len(t) <= max {
		return t
	}
	return t[:max] + "..."
}
