package catalog

import (
	"context"
	"encoding/json"
	"strings"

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

	if err := s.saveSearchDocs(ctx, docs); err != nil {
		return 0, err
	}
	return len(docs), nil
}

// A live search can rediscover a document with a coarser payload than the one
// already stored (fewer ids, no release date). Keep the richer document's
// payload while adding new aliases.
func (s *Service) saveSearchDocs(ctx context.Context, docs []store.SearchDoc) error {
	const batch = 200
	for start := 0; start < len(docs); start += batch {
		end := min(start+batch, len(docs))
		keys := make([]string, 0, end-start)
		for _, doc := range docs[start:end] {
			keys = append(keys, doc.Key)
		}
		hits, err := s.repo.DocsByKeys(ctx, keys)
		if err != nil {
			s.logger.Warn("existing docs read failed", "err", err.Error())
			hits = map[string]store.SearchHit{}
		}

		keep := docs[start:start]
		for index := start; index < end; index++ {
			hit, ok := hits[docs[index].Key]
			if !ok {
				keep = append(keep, docs[index])
				continue
			}
			if hit.Terms != "" {
				docs[index].Terms = append(docs[index].Terms, strings.Fields(hit.Terms)...)
			}
			if richerPayload(hit.Payload, docs[index].Payload) {
				continue
			}
			keep = append(keep, docs[index])
		}
		if len(keep) == 0 {
			continue
		}
		if err := s.repo.SaveSearchDocs(ctx, keep); err != nil {
			return err
		}
	}
	return nil
}

func richerPayload(existing, incoming []byte) bool {
	var oldCard, newCard Card
	if json.Unmarshal(existing, &oldCard) != nil || json.Unmarshal(incoming, &newCard) != nil {
		return false
	}
	if oldCard.Available && !newCard.Available {
		return true
	}
	return oldCard.ReleaseDate != nil && newCard.ReleaseDate == nil
}
