package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"openruntimes/handler/internal/app"
	"openruntimes/handler/internal/catalog"
	"openruntimes/handler/internal/config"
	"openruntimes/handler/internal/store"
)

const (
	defaultBatch    = 200
	aniListInterval = 2100 * time.Millisecond
)

type pagePayload struct {
	Kind  catalog.Kind   `json:"kind"`
	Items []catalog.Card `json:"items"`
}

func main() {
	batch := flag.Int("batch", defaultBatch, "docs per transaction")
	prune := flag.Bool("prune", false, "delete search docs without a poster")
	anilist := flag.Int("anilist", 0, "AniList pages per list to crawl into the index (50 titles each)")
	anilistList := flag.String("anilist-list", "", "only crawl this AniList list (popular, top)")
	flag.Parse()

	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	db, err := store.Open(ctx, cfg.Turso.URL, cfg.Turso.Token)
	if err != nil {
		logger.Error("turso unavailable", "err", err.Error())
		os.Exit(1)
	}
	defer db.Close()

	if *anilist > 0 {
		service := catalog.NewService(app.Providers(cfg), db, logger)
		if err := crawlAniList(ctx, service, *anilist, *anilistList, logger); err != nil {
			logger.Error("anilist crawl failed", "err", err.Error())
			os.Exit(1)
		}
		return
	}

	if *prune {
		removed, err := pruneUnready(ctx, db, logger)
		if err != nil {
			logger.Error("prune failed", "err", err.Error())
		} else {
			logger.Info("pruned unready docs", "docs", removed)
		}
	}

	pages, err := db.AllPages(ctx)
	if err != nil {
		logger.Error("pages read failed", "err", err.Error())
		os.Exit(1)
	}

	byKey := map[string]store.SearchDoc{}
	for _, page := range pages {
		var payload pagePayload
		if err := json.Unmarshal(page.Payload, &payload); err != nil {
			logger.Warn("page decode failed", "id", page.ID, "err", err.Error())
			continue
		}
		for _, card := range payload.Items {
			doc := catalog.SearchDoc(card, page.GeneratedAt)
			if existing, ok := byKey[card.Key]; ok && existing.Available && !doc.Available {
				continue
			}
			byKey[card.Key] = doc
		}
	}

	docs := make([]store.SearchDoc, 0, len(byKey))
	for _, doc := range byKey {
		docs = append(docs, doc)
	}

	preserveTerms(ctx, db, docs, *batch, logger)

	written := 0
	for start := 0; start < len(docs); start += *batch {
		end := min(start+*batch, len(docs))
		if err := db.SaveSearchDocs(ctx, docs[start:end]); err != nil {
			logger.Error("index write failed", "err", err.Error())
			os.Exit(1)
		}
		written += end - start
	}

	logger.Info("index built", "docs", written, "pages", len(pages))
}

func pruneUnready(ctx context.Context, db *store.Store, logger *slog.Logger) (int, error) {
	docs, err := db.AllSearchDocs(ctx)
	if err != nil {
		return 0, err
	}

	keys := []string{}
	for _, doc := range docs {
		var card catalog.Card
		if err := json.Unmarshal(doc.Payload, &card); err != nil {
			keys = append(keys, doc.Key)
			continue
		}
		if card.Poster == nil || *card.Poster == "" {
			keys = append(keys, doc.Key)
		}
	}

	if len(keys) == 0 {
		return 0, nil
	}
	if err := db.DeleteSearchDocs(ctx, keys); err != nil {
		return 0, err
	}
	return len(keys), nil
}

func crawlAniList(ctx context.Context, service *catalog.Service, pages int, list string, logger *slog.Logger) error {
	lists := []string{catalog.ListPopular, catalog.ListTop}
	if list != "" {
		if !catalog.IsList(list) {
			return fmt.Errorf("unknown list %q", list)
		}
		lists = []string{list}
	}

	for _, name := range lists {
		total := 0
		last := time.Time{}
		for page := 1; page <= pages; page++ {
			if ctx.Err() != nil {
				logger.Warn("anilist crawl deadline reached", "list", name, "page", page)
				break
			}

			// Unauthenticated AniList allows 30 requests/min (x-ratelimit-limit).
			if wait := aniListInterval - time.Since(last); wait > 0 {
				select {
				case <-ctx.Done():
				case <-time.After(wait):
				}
			}
			last = time.Now()

			docs, err := service.IndexAniList(ctx, name, page, catalog.AniListPageSize)
			if err != nil {
				logger.Warn("anilist page failed", "list", name, "page", page, "err", err.Error())
				continue
			}
			total += docs
			logger.Info("anilist crawled", "list", name, "page", page, "docs", total)
		}
	}
	return nil
}

func preserveTerms(ctx context.Context, db *store.Store, docs []store.SearchDoc, batch int, logger *slog.Logger) {
	keys := make([]string, 0, len(docs))
	for _, doc := range docs {
		keys = append(keys, doc.Key)
	}

	terms := map[string]string{}
	for start := 0; start < len(keys); start += batch {
		hits, err := db.DocsByKeys(ctx, keys[start:min(start+batch, len(keys))])
		if err != nil {
			logger.Warn("existing terms read failed", "err", err.Error())
			return
		}
		for key, hit := range hits {
			if hit.Terms != "" {
				terms[key] = hit.Terms
			}
		}
	}

	for index := range docs {
		if value, ok := terms[docs[index].Key]; ok {
			docs[index].Terms = strings.Fields(value)
		}
	}
}
