package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"openruntimes/handler/internal/app"
	"openruntimes/handler/internal/catalog"
	"openruntimes/handler/internal/config"
	"openruntimes/handler/internal/store"
)

const (
	defaultDepth = 50
	pageSize     = 20
	batchSize    = 8
	runTimeout   = 14 * time.Minute
)

type target struct {
	kind catalog.Kind
	list string
}

var plan = []target{
	{catalog.KindMovie, catalog.ListPopular},
	{catalog.KindMovie, catalog.ListTop},
	{catalog.KindTV, catalog.ListPopular},
	{catalog.KindTV, catalog.ListTop},
	{catalog.KindAnime, catalog.ListPopular},
	{catalog.KindAnime, catalog.ListTop},
	{catalog.KindDorama, catalog.ListPopular},
	{catalog.KindDorama, catalog.ListTop},
}

type pagePayload struct {
	Kind         catalog.Kind   `json:"kind"`
	List         string         `json:"list"`
	Page         int            `json:"page"`
	TotalPages   int            `json:"totalPages"`
	TotalResults int            `json:"totalResults"`
	GeneratedAt  string         `json:"generatedAt"`
	Items        []catalog.Card `json:"items"`
}

func main() {
	from := flag.Int("from", 1, "first page to build")
	to := flag.Int("to", defaultDepth, "last page to build")
	depth := flag.Int("depth", defaultDepth, "advertised total pages")
	kind := flag.String("kind", "", "only rebuild this kind (movie, tv, anime, dorama)")
	list := flag.String("list", "", "only rebuild this list (popular, top)")
	flag.Parse()

	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()

	db, err := store.Open(ctx, cfg.Turso.URL, cfg.Turso.Token)
	if err != nil {
		logger.Error("turso unavailable", "err", err.Error())
		os.Exit(1)
	}
	defer db.Close()

	service := catalog.NewService(app.Providers(cfg), db, logger)
	generatedAt := catalog.NowISO()

	total := 0
	for _, item := range plan {
		if *kind != "" && string(item.kind) != *kind {
			continue
		}
		if *list != "" && item.list != *list {
			continue
		}

		started := time.Now()
		built := rebuildList(ctx, db, service, item, generatedAt, *from, *to, *depth, logger)
		total += built
		logger.Info("list rebuilt",
			"kind", item.kind,
			"list", item.list,
			"pages", built,
			"took", time.Since(started).String(),
		)
	}

	logger.Info("pages ready", "pages", total, "generatedAt", generatedAt)
	if total == 0 {
		os.Exit(1)
	}
}

func rebuildList(ctx context.Context, db *store.Store, service *catalog.Service, item target, generatedAt string, from, to, depth int, logger *slog.Logger) int {
	batch := []store.Page{}
	docs := []store.SearchDoc{}
	built := 0

	flush := func() {
		if len(batch) == 0 {
			return
		}
		if err := db.SavePages(ctx, batch); err != nil {
			logger.Error("save pages failed", "kind", item.kind, "list", item.list, "err", err.Error())
		}
		if err := db.SaveSearchDocs(ctx, docs); err != nil {
			logger.Error("save search docs failed", "kind", item.kind, "list", item.list, "err", err.Error())
		}
		batch = batch[:0]
		docs = docs[:0]
	}

	for page := from; page <= to; page++ {
		if ctx.Err() != nil {
			logger.Warn("build deadline reached", "kind", item.kind, "list", item.list, "page", page)
			break
		}

		cards, err := service.ListPage(ctx, item.kind, item.list, page, pageSize)
		if err != nil {
			logger.Warn("page build failed", "kind", item.kind, "list", item.list, "page", page, "err", err.Error())
			continue
		}

		payload, err := json.Marshal(pagePayload{
			Kind:         item.kind,
			List:         item.list,
			Page:         page,
			TotalPages:   depth,
			TotalResults: len(cards),
			GeneratedAt:  generatedAt,
			Items:        cards,
		})
		if err != nil {
			logger.Error("page encode failed", "err", err.Error())
			continue
		}

		batch = append(batch, store.Page{
			ID:          fmt.Sprintf("%s:%s:%d", item.kind, item.list, page),
			Payload:     payload,
			GeneratedAt: generatedAt,
		})
		for _, card := range cards {
			docs = append(docs, catalog.SearchDoc(card, generatedAt))
		}
		built++

		if len(batch) >= batchSize {
			flush()
		}
	}

	flush()
	return built
}
