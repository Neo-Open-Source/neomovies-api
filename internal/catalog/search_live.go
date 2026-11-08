package catalog

import (
	"context"

	"openruntimes/handler/internal/platform/jsonx"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/sync/errgroup"

	"openruntimes/handler/internal/platform/httpx"
	"openruntimes/handler/internal/provider/kinopoisk"
	"openruntimes/handler/internal/provider/kodik"
	"openruntimes/handler/internal/store"
)

func (s *Service) Search(ctx context.Context, params SearchParams) (*SearchResult, error) {
	page := max(1, params.Page)
	limit := params.Limit
	if limit <= 0 {
		limit = searchDefaultLimit
	}
	limit = min(limit, searchMaxLimit)

	query := strings.TrimSpace(params.Query)
	if query == "" {
		return &SearchResult{Items: []Card{}, Page: page, GeneratedAt: jsonx.Ptr(NowISO())}, nil
	}

	cacheKey := strings.Join([]string{query, params.Genre, params.Tag, params.Studio, strconv.Itoa(page), strconv.Itoa(limit), kindString(params.Kind)}, "|")
	if cached, ok := s.search.Get(cacheKey); ok {
		return cached, nil
	}

	searchCtx, cancel := context.WithTimeout(ctx, searchTimeout)
	defer cancel()

	metadata, err := s.collectMetadata(searchCtx, query, params.Kind, page, limit)
	if err != nil {
		return nil, err
	}

	candidates := filterByKind(mergeCandidates(metadata), params.Kind)
	ranked := rankCandidates(candidates, query)
	selected := ranked[:min(len(ranked), limit)]

	items := displayableCards(DedupeCards(filterCardsByKind(buildCards(s.resolveAll(searchCtx, selected)), params.Kind)))
	if params.Genre != "" || params.Tag != "" || params.Studio != "" {
		filtered := items[:0]
		for _, card := range items {
			if matchesFilters(card, params.Genre, params.Tag, params.Studio) {
				filtered = append(filtered, card)
			}
		}
		items = filtered
	}
	totalPages := 0
	if len(items) > 0 {
		totalPages = 1
	}

	result := &SearchResult{
		Items:        items,
		Page:         page,
		TotalPages:   totalPages,
		TotalResults: len(items),
		GeneratedAt:  jsonx.Ptr(NowISO()),
	}

	docs := make([]store.SearchDoc, 0, len(items))
	for _, card := range items {
		if !indexableCard(card) {
			continue
		}
		docs = append(docs, SearchDoc(card, NowISO()))
	}
	if err := s.saveSearchDocs(ctx, docs); err != nil {
		s.logger.Warn("index save failed", "err", httpx.Redact(err.Error()))
	} else {
		s.index.Clear()
	}

	s.search.Set(cacheKey, result)
	return result, nil
}

func (s *Service) collectMetadata(ctx context.Context, query string, kind *Kind, page, limit int) (metadataResults, error) {
	results := metadataResults{}

	var mu sync.Mutex
	var failures []error
	sources := 0

	group, groupCtx := errgroup.WithContext(ctx)
	run := func(source string, target *[]candidate, fetch func(context.Context) ([]candidate, error)) {
		sources++
		group.Go(func() error {
			items, err := fetch(groupCtx)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failures = append(failures, err)
				s.logger.Warn("metadata source failed", "source", source, "err", httpx.Redact(err.Error()))
				return nil
			}
			*target = items
			return nil
		})
	}

	run("kodik", &results.kodik, func(ctx context.Context) ([]candidate, error) {
		found, err := s.kodik.Search(ctx, kodik.SearchOptions{Title: query, Limit: kodikSearchLimit})
		if err != nil {
			return nil, err
		}

		tokens := queryTokens(query)
		items := make([]candidate, 0, len(found))
		for _, raw := range found {
			payload, ok := NormalizeKodik(raw)
			if !ok {
				continue
			}
			item := candidateFromPayload(payload)
			if kind != nil && item.Kind != *kind {
				continue
			}
			if !searchableCandidate(item) || !candidateMatchesTokens(item, tokens) {
				continue
			}
			items = append(items, item)
		}
		return items, nil
	})

	run("tmdb", &results.tmdb, func(ctx context.Context) ([]candidate, error) {
		found, err := s.tmdb.Search(ctx, query, tmdbMedia(kind), page)
		if err != nil {
			return nil, err
		}
		return convert(found, candidateFromTMDB), nil
	})

	if s.kinopoisk != nil && s.kinopoisk.Token != "" {
		run("kinopoisk", &results.kinopoisk, func(ctx context.Context) ([]candidate, error) {
			found, err := s.kinopoisk.Search(ctx, query, page)
			if err != nil {
				return nil, err
			}
			return convertKinopoisk(found), nil
		})
	}

	if s.shikimori != nil && wantsAnime(kind) {
		run("shikimori", &results.shikimori, func(ctx context.Context) ([]candidate, error) {
			found, err := s.shikimori.Search(ctx, query, page, limit)
			if err != nil {
				return nil, err
			}
			return convert(found, candidateFromShikimori), nil
		})
	}

	if s.anilist != nil && wantsAnime(kind) {
		run("anilist", &results.anilist, func(ctx context.Context) ([]candidate, error) {
			found, err := s.anilist.Search(ctx, query, page, limit)
			if err != nil {
				return nil, err
			}
			return convert(found, candidateFromAniList), nil
		})
	}

	_ = group.Wait()

	if len(failures) == sources {
		return metadataResults{}, failures[0]
	}
	return results, nil
}

func convert[T any](items []T, mapper func(T) candidate) []candidate {
	candidates := make([]candidate, 0, len(items))
	for _, item := range items {
		candidates = append(candidates, mapper(item))
	}
	return candidates
}

func convertKinopoisk(items []kinopoisk.Result) []candidate {
	candidates := make([]candidate, 0, len(items))
	for _, item := range items {
		if item.FilmID <= 0 || item.Title() == "" {
			continue
		}
		candidates = append(candidates, candidateFromKinopoisk(item))
	}
	return candidates
}

func tmdbMedia(kind *Kind) string {
	if kind == nil {
		return "multi"
	}
	switch *kind {
	case KindMovie:
		return "movie"
	case KindTV, KindDorama:
		return "tv"
	}
	return "multi"
}

func wantsAnime(kind *Kind) bool {
	return kind == nil || *kind == KindAnime
}

func displayableCards(cards []Card) []Card {
	filtered := make([]Card, 0, len(cards))
	for _, card := range cards {
		if card.Poster == nil || *card.Poster == "" || IsNoisyCard(card) {
			continue
		}
		filtered = append(filtered, card)
	}
	return filtered
}

func indexableCard(card Card) bool {
	if card.Poster == nil || *card.Poster == "" || IsNoisyCard(card) {
		return false
	}
	return card.Available || (card.Rating != nil && *card.Rating > 0)
}
