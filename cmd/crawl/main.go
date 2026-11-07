package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"time"

	"openruntimes/handler/internal/catalog"
	"openruntimes/handler/internal/config"
	"openruntimes/handler/internal/provider/kodik"
	"openruntimes/handler/internal/store"
)

func main() {
	maxPages := flag.Int("pages", 100, "Kodik list pages to crawl (100 items each)")
	flag.Parse()

	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()

	db, err := store.Open(ctx, cfg.Turso.URL, cfg.Turso.Token)
	if err != nil {
		logger.Error("turso unavailable", "err", err.Error())
		os.Exit(1)
	}
	defer db.Close()

	client := kodik.New(cfg.Kodik.Token, cfg.Kodik.BaseURL)
	generatedAt := catalog.NowISO()

	token := ""
	crawled := 0
	for page := 1; page <= *maxPages; page++ {
		result, err := client.List(ctx, kodik.PageOptions{NextToken: token, Sort: "created_at"})
		if err != nil {
			logger.Error("kodik list failed", "page", page, "err", err.Error())
			break
		}

		batch := make([]store.SearchDoc, 0, len(result.Items))
		for _, raw := range result.Items {
			payload, ok := catalog.NormalizeKodik(raw)
			if !ok {
				continue
			}
			card := catalog.ToCard(catalog.MergeProvider(nil, *payload, generatedAt))
			card.Available = payload.Kodik != nil && payload.Kodik.Playable
			batch = append(batch, catalog.SearchDoc(card, generatedAt))
		}

		if err := db.SaveSearchDocs(ctx, batch); err != nil {
			logger.Error("index write failed", "page", page, "err", err.Error())
			break
		}
		crawled += len(batch)

		logger.Info("crawled", "page", page, "docs", crawled)
		token = result.NextToken
		if token == "" {
			break
		}
	}

	logger.Info("crawl done", "docs", crawled)
}
