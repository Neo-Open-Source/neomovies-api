package catalog

import (
	"context"
	"slices"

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

	selected := candidates[:min(len(candidates), limit)]
	return buildOrderedCards(s.resolveAll(ctx, selected)), nil
}

func (s *Service) listCandidates(ctx context.Context, kind Kind, list string, page int) ([]candidate, error) {
	switch kind {
	case KindMovie, KindTV:
		media := "movie"
		if kind == KindTV {
			media = "tv"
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

func buildOrderedCards(resolved []resolvedCandidate) []Card {
	now := NowISO()
	cards := make([]Card, len(resolved))
	for index, item := range resolved {
		cards[index] = item.card(now)
	}
	return cards
}
