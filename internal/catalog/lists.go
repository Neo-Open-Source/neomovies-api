package catalog

import (
	"context"
	"slices"
	"time"

	"openruntimes/handler/internal/provider/tmdb"
)

const (
	ListPopular = "popular"
	ListTop     = "top"

	ListsCacheControl = "public, max-age=300, stale-while-revalidate=600"
)

var Lists = []string{ListPopular, ListTop}

func IsList(value string) bool {
	return slices.Contains(Lists, value)
}

func (s *Service) ListPage(ctx context.Context, kind Kind, list string, page, limit int) ([]Card, error) {
	candidates, err := s.listCandidates(ctx, kind, list, page)
	if err != nil {
		return nil, err
	}
	candidates = slices.DeleteFunc(candidates, func(item candidate) bool {
		return !releasedBy(item.ReleaseDate, item.Status)
	})

	selected := candidates[:min(len(candidates), limit)]
	cards := buildOrderedCards(s.resolveAll(ctx, selected))
	return slices.DeleteFunc(cards, func(card Card) bool { return !IsFeedCard(card) || !card.Available }), nil
}

func releasedBy(date *string, status *Status) bool {
	if status != nil && *status == StatusAnons {
		return false
	}
	if date == nil || len(*date) < 10 {
		return true
	}
	releaseDate, err := time.Parse("2006-01-02", (*date)[:10])
	if err != nil {
		return true
	}
	return !releaseDate.After(time.Now().UTC())
}

func (s *Service) listCandidates(ctx context.Context, kind Kind, list string, page int) ([]candidate, error) {
	switch kind {
	case KindMovie, KindTV:
		media := "movie"
		if kind == KindTV {
			media = "tv"
		}
		if kind == KindTV && list == ListPopular {
			results, err := s.tmdb.Trending(ctx, "tv", "week", page)
			if err != nil {
				return nil, err
			}
			return convert(scriptedTV(results), candidateFromTMDB), nil
		}
		return s.tmdbList(ctx, media, list, page)
	case KindAnime:
		order := "popularity"
		if list == ListTop {
			order = "ranked"
		}
		results, err := s.shikimori.Ranking(ctx, order, page, 20)
		if err != nil {
			return nil, err
		}
		return convert(results, candidateFromShikimori), nil
	case KindDorama:
		sortBy := "popularity.desc"
		if list == ListTop {
			sortBy = "vote_average.desc"
		}
		results, err := s.tmdb.DiscoverKoreanTV(ctx, sortBy, page)
		if err != nil {
			return nil, err
		}
		return convert(results, candidateFromTMDB), nil
	}
	return nil, nil
}

func (s *Service) tmdbList(ctx context.Context, media, list string, page int) ([]candidate, error) {
	var results []tmdb.Result
	var err error

	switch list {
	case ListPopular:
		results, err = s.tmdb.Popular(ctx, media, page)
	case ListTop:
		results, err = s.tmdb.TopRated(ctx, media, page)
	}
	if err != nil {
		return nil, err
	}
	return convert(results, candidateFromTMDB), nil
}

var nonScriptedTVGenres = map[float64]bool{
	10763: true, // news
	10764: true, // reality
	10766: true, // soap
	10767: true, // talk
}

func scriptedTV(results []tmdb.Result) []tmdb.Result {
	filtered := make([]tmdb.Result, 0, len(results))
	for _, result := range results {
		if slices.ContainsFunc(result.GenreIDs, func(id float64) bool { return nonScriptedTVGenres[id] }) {
			continue
		}
		filtered = append(filtered, result)
	}
	return filtered
}

func buildOrderedCards(resolved []resolvedCandidate) []Card {
	now := NowISO()
	cards := make([]Card, len(resolved))
	for index, item := range resolved {
		cards[index] = item.card(now)
	}
	return cards
}
