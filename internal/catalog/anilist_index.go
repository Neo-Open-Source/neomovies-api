package catalog

import (
	"context"

	"openruntimes/handler/internal/provider/anilist"
	"openruntimes/handler/internal/store"
)

const AniListPageSize = 50

// Shikimori hides part of its catalog (including LGBTQ+ titles), AniList keeps
// listing them, so the search index is fed from AniList rankings as well.
func (s *Service) IndexAniList(ctx context.Context, list string, page, limit int) (int, error) {
	if s.anilist == nil {
		return 0, nil
	}

	sortBy := anilist.SortPopularity
	if list == ListTop {
		sortBy = anilist.SortScore
	}

	found, err := s.anilist.Top(ctx, sortBy, page, limit)
	if err != nil {
		return 0, err
	}

	resolved := s.resolveAll(ctx, convert(found, candidateFromAniList))
	now := NowISO()

	docs := make([]store.SearchDoc, 0, len(resolved))
	for _, item := range resolved {
		card := item.card(now)
		if !indexableCard(card) {
			continue
		}
		docs = append(docs, SearchDoc(card, now))
	}

	if err := s.repo.SaveSearchDocs(ctx, docs); err != nil {
		return 0, err
	}
	return len(docs), nil
}
