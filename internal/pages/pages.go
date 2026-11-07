package pages

import (
	"context"
	"log/slog"
	"time"

	"openruntimes/handler/internal/cache"
	"openruntimes/handler/internal/platform/httpx"
	"openruntimes/handler/internal/store"
)

const (
	cacheTTL  = 2 * time.Minute
	memoryTTL = 60 * time.Second
	memoryCap = 10_000
)

type Reader struct {
	store  *store.Store
	cache  *cache.Cache
	memory *cache.Memory[[]byte]
	logger *slog.Logger
}

func NewReader(store *store.Store, redis *cache.Cache, logger *slog.Logger) *Reader {
	return &Reader{
		store:  store,
		cache:  redis,
		memory: cache.NewMemory[[]byte](memoryTTL, memoryCap),
		logger: logger,
	}
}

func (r *Reader) Get(ctx context.Context, id string) ([]byte, bool, error) {
	if cached, ok := r.memory.Get(id); ok {
		return cached, true, nil
	}

	if r.cache != nil {
		cached, ok, err := r.cache.Get(ctx, id)
		if err != nil {
			r.logger.Warn("page cache read failed", "err", httpx.Redact(err.Error()))
		} else if ok {
			r.memory.Set(id, cached)
			return cached, true, nil
		}
	}

	page, ok, err := r.store.Page(ctx, id)
	if err != nil || !ok {
		return nil, ok, err
	}

	r.memory.Set(id, page.Payload)
	if r.cache != nil {
		if err := r.cache.Set(ctx, id, page.Payload, cacheTTL); err != nil {
			r.logger.Warn("page cache write failed", "err", httpx.Redact(err.Error()))
		}
	}
	return page.Payload, true, nil
}
