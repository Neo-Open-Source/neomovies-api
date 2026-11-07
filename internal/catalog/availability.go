package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"openruntimes/handler/internal/platform/httpx"
	"openruntimes/handler/internal/platform/jsonx"
	"openruntimes/handler/internal/provider/alloha"
	"openruntimes/handler/internal/provider/kodik"
	"openruntimes/handler/internal/provider/tmdb"
	"openruntimes/handler/internal/store"
)

type resolvedCandidate struct {
	candidate candidate
	payloads  []Payload
}

func (s *Service) resolveAll(ctx context.Context, candidates []candidate) []resolvedCandidate {
	resolved := make([]resolvedCandidate, len(candidates))

	var mu sync.Mutex
	verdicts := []store.Verdict{}

	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(resolveConcurrency)
	for index, item := range candidates {
		group.Go(func() error {
			payloads, verdict, err := s.resolveAvailability(groupCtx, item)

			mu.Lock()
			resolved[index] = resolvedCandidate{candidate: item, payloads: payloads}
			if verdict != nil {
				verdicts = append(verdicts, *verdict)
			}
			mu.Unlock()

			if err != nil {
				s.logger.Warn("availability check failed", "key", item.key(), "err", httpx.Redact(err.Error()))
			}
			return nil
		})
	}
	_ = group.Wait()

	if len(verdicts) > 0 {
		if err := s.repo.SaveVerdicts(ctx, verdicts); err != nil {
			s.logger.Warn("verdict save failed", "err", httpx.Redact(err.Error()))
		}
	}

	return resolved
}

func (s *Service) resolveAvailability(ctx context.Context, item candidate) ([]Payload, *store.Verdict, error) {
	key := availabilityKey(item)

	if key != "" {
		if cached, ok := s.availability.Get(key); ok {
			return cached, nil, nil
		}
		if verdict, ok, err := s.repo.Verdict(ctx, key); err != nil {
			s.logger.Warn("verdict read failed", "key", key, "err", httpx.Redact(err.Error()))
		} else if ok && verdictFresh(verdict) {
			switch verdict.Status {
			case verdictFound:
				if payloads, err := decodePayloads(verdict.Payload); err == nil {
					s.availability.Set(key, payloads)
					return payloads, nil, nil
				}
			case verdictMissing:
				return nil, nil, nil
			}
		}
	}

	var payloads []Payload
	var err error
	switch {
	case item.KPID != nil || item.IMDBID != nil:
		payloads, err = s.resolveKnownIDs(ctx, item)
	case item.TMDBID != nil:
		payloads, err = s.resolveByTmdb(ctx, item)
	case item.ShikimoriID != nil:
		payloads, err = s.resolveByShikimori(ctx, item)
	case item.Kind == KindAnime:
		payloads, err = s.resolveAnimeByTitle(ctx, item)
	}

	if err != nil {
		return payloads, nil, err
	}
	if key != "" && len(payloads) > 0 {
		s.availability.Set(key, payloads)
	}
	return payloads, newVerdict(key, payloads), nil
}

func availabilityKey(item candidate) string {
	parts := []string{}
	if item.KPID != nil {
		parts = append(parts, "kp:"+jsonx.Format(*item.KPID))
	}
	if item.IMDBID != nil && *item.IMDBID != "" {
		parts = append(parts, "imdb:"+*item.IMDBID)
	}
	if item.TMDBID != nil {
		parts = append(parts, "tmdb:"+jsonx.Format(*item.TMDBID))
	}
	if item.ShikimoriID != nil {
		parts = append(parts, "shikimori:"+jsonx.Format(*item.ShikimoriID))
	}
	if item.AniListID != nil {
		parts = append(parts, "anilist:"+jsonx.Format(*item.AniListID))
	}
	if item.MALID != nil {
		parts = append(parts, "mal:"+jsonx.Format(*item.MALID))
	}
	return strings.Join(parts, "|")
}

func (s *Service) resolveKnownIDs(ctx context.Context, item candidate) ([]Payload, error) {
	var mu sync.Mutex
	var payloads []Payload
	var failures []error

	group, groupCtx := errgroup.WithContext(ctx)
	group.Go(func() error {
		payload, err := s.allohaPayload(groupCtx, item)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			failures = append(failures, err)
			return nil
		}
		if payload != nil {
			payloads = append(payloads, *payload)
		}
		return nil
	})
	group.Go(func() error {
		payload, err := s.kodikPayload(groupCtx, item)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			failures = append(failures, err)
			return nil
		}
		if payload != nil {
			payloads = append(payloads, *payload)
		}
		return nil
	})
	_ = group.Wait()

	if len(failures) == 2 {
		return nil, errors.Join(failures...)
	}
	return payloads, nil
}

func (s *Service) resolveAnimeByTitle(ctx context.Context, item candidate) ([]Payload, error) {
	if item.MALID != nil && s.kodik != nil {
		if payloads, ok := s.kodikByShikimoriID(ctx, item, *item.MALID); ok {
			return payloads, nil
		}
	}

	title := derefString(item.TitleOriginal)
	if title == "" {
		title = item.Title
	}

	if title != "" && s.shikimori != nil {
		found, err := s.shikimori.Search(ctx, title, 1, 5)
		if err == nil {
			for _, result := range found {
				if item.Year != nil && result.Year() != nil && *item.Year != *result.Year() {
					continue
				}
				item.ShikimoriID = jsonx.Ptr(result.ID)
				return s.resolveByShikimori(ctx, item)
			}
		}
	}

	if s.tmdb != nil {
		if result, ok := s.tmdbMatch(ctx, item); ok {
			return s.resolveByTmdb(ctx, candidateFromTMDB(result))
		}
	}
	return nil, nil
}

func (s *Service) kodikByShikimoriID(ctx context.Context, item candidate, id float64) ([]Payload, bool) {
	results, err := s.kodik.Search(ctx, kodik.SearchOptions{ShikimoriID: jsonx.Ptr(id), Limit: 3})
	if err != nil {
		return nil, false
	}

	for _, raw := range results {
		payload, ok := NormalizeKodik(raw)
		if !ok {
			continue
		}
		other := candidateFromPayload(payload)
		if !sameWork(item, other) {
			continue
		}

		item.ShikimoriID = jsonx.Ptr(id)
		item.KPID = firstNonNil(item.KPID, payload.Kodik.KPID)
		item.IMDBID = firstNonNil(item.IMDBID, payload.Kodik.IMDBID)

		payloads := []Payload{*payload}
		if allohaPayload, allohaErr := s.allohaPayload(ctx, item); allohaErr == nil && allohaPayload != nil {
			payloads = append(payloads, *allohaPayload)
		}
		return payloads, true
	}
	return nil, false
}

func (s *Service) tmdbMatch(ctx context.Context, item candidate) (tmdb.Result, bool) {
	titles := []string{}
	if item.TitleOriginal != nil {
		titles = append(titles, *item.TitleOriginal)
	}
	titles = append(titles, item.Title)
	titles = append(titles, item.Aliases...)

	seen := map[string]bool{}
	for _, title := range titles {
		title = strings.TrimSpace(title)
		if title == "" || seen[title] {
			continue
		}
		seen[title] = true

		results, err := s.tmdb.Search(ctx, title, "multi", 1)
		if err != nil {
			continue
		}
		for _, result := range results {
			if result.Year() == nil {
				continue
			}
			if item.Year != nil && *item.Year != *result.Year() {
				continue
			}
			if !aliasesIntersect(item, candidateFromTMDB(result)) {
				continue
			}
			return result, true
		}
	}
	return tmdb.Result{}, false
}

func sameWork(a, b candidate) bool {
	if a.Year != nil && b.Year != nil && *a.Year != *b.Year {
		return false
	}
	if aliasesIntersect(a, b) {
		return true
	}
	return a.Year != nil && b.Year != nil && *a.Year == *b.Year
}

func (s *Service) resolveByShikimori(ctx context.Context, item candidate) ([]Payload, error) {
	payload, kodikErr := s.kodikPayload(ctx, item)

	payloads := []Payload{}
	if payload != nil {
		payloads = append(payloads, *payload)
		if payload.Kodik != nil {
			allohaPayload, allohaErr := s.allohaPayload(ctx, withKodikIDs(item, payload))
			if allohaPayload != nil {
				payloads = append(payloads, *allohaPayload)
			}
			if allohaErr != nil {
				s.logger.Warn("partial availability check", "key", item.key(), "err", httpx.Redact(allohaErr.Error()))
			}
		}
	}

	if len(payloads) == 0 {
		allohaPayload, allohaErr := s.allohaByTitle(ctx, item)
		if allohaPayload != nil {
			payloads = append(payloads, *allohaPayload)
		}
		if allohaErr != nil && kodikErr == nil {
			return nil, allohaErr
		}
	}

	if len(payloads) > 0 {
		return payloads, nil
	}
	return nil, kodikErr
}

func (s *Service) allohaByTitle(ctx context.Context, item candidate) (*Payload, error) {
	if s.tmdb == nil || s.alloha == nil {
		return nil, nil
	}

	title := animeSearchTitle(item)
	if title == "" {
		return nil, nil
	}

	results, err := s.tmdb.Search(ctx, title, "multi", 1)
	if err != nil {
		return nil, err
	}
	for _, result := range results {
		if result.Year() == nil {
			continue
		}
		if item.Year != nil && *item.Year != *result.Year() {
			continue
		}
		if !aliasesIntersect(item, candidateFromTMDB(result)) {
			continue
		}
		return s.allohaPayload(ctx, candidateFromTMDB(result))
	}
	return nil, nil
}

func animeSearchTitle(item candidate) string {
	candidates := []string{derefString(item.TitleOriginal), item.Title}
	candidates = append(candidates, item.Aliases...)
	for _, value := range candidates {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func withKodikIDs(item candidate, payload *Payload) candidate {
	if payload.Kodik == nil {
		return item
	}
	item.KPID = firstNonNil(item.KPID, payload.Kodik.KPID)
	item.IMDBID = firstNonNil(item.IMDBID, payload.Kodik.IMDBID)
	return item
}

func (s *Service) resolveByTmdb(ctx context.Context, item candidate) ([]Payload, error) {
	item = s.withExternalIMDB(ctx, item)

	if item.IMDBID != nil {
		return s.resolveKnownIDs(ctx, item)
	}

	payload, err := s.allohaPayload(ctx, item)
	if payload == nil {
		return nil, err
	}

	payloads := []Payload{*payload}
	kodikPayload, kodikErr := s.kodikPayload(ctx, withAllohaIDs(item, payload))
	if kodikPayload != nil {
		payloads = append(payloads, *kodikPayload)
	}
	if kodikErr != nil {
		s.logger.Warn("partial availability check", "key", item.key(), "err", httpx.Redact(kodikErr.Error()))
	}
	return payloads, nil
}

func (s *Service) withExternalIMDB(ctx context.Context, item candidate) candidate {
	if item.IMDBID != nil || item.TMDBID == nil {
		return item
	}

	media := "movie"
	if item.Kind == KindTV || item.Kind == KindDorama {
		media = "tv"
	}

	imdb, err := s.tmdb.ExternalIMDB(ctx, media, *item.TMDBID)
	if err != nil {
		s.logger.Warn("external ids failed", "key", item.key(), "err", httpx.Redact(err.Error()))
		return item
	}
	if imdb != nil {
		item.IMDBID = imdb
	}
	return item
}

func withAllohaIDs(item candidate, payload *Payload) candidate {
	if payload.Alloha == nil {
		return item
	}
	item.KPID = firstNonNil(item.KPID, payload.Alloha.KPID)
	item.IMDBID = firstNonNil(item.IMDBID, payload.Alloha.IMDBID)
	item.TMDBID = firstNonNil(item.TMDBID, payload.Alloha.TMDBID)
	return item
}

func (s *Service) allohaPayload(ctx context.Context, item candidate) (*Payload, error) {
	if s.alloha == nil {
		return nil, nil
	}
	if item.KPID == nil && item.IMDBID == nil && item.TMDBID == nil {
		return nil, nil
	}

	raw, err := s.alloha.Detail(ctx, alloha.DetailParams{KPID: item.KPID, IMDBID: item.IMDBID, TMDBID: item.TMDBID})
	if err != nil || raw == nil {
		return nil, err
	}

	payload, ok := NormalizeAlloha(*raw)
	if !ok {
		return nil, nil
	}
	return payload, nil
}

func (s *Service) kodikPayload(ctx context.Context, item candidate) (*Payload, error) {
	if s.kodik == nil {
		return nil, nil
	}
	if item.KPID == nil && item.IMDBID == nil && item.ShikimoriID == nil {
		return nil, nil
	}

	found, err := s.kodik.Search(ctx, kodik.SearchOptions{
		KinopoiskID: item.KPID,
		ShikimoriID: item.ShikimoriID,
		IMDBID:      item.IMDBID,
		Limit:       1,
	})
	if err != nil || len(found) == 0 {
		return nil, err
	}

	payload, ok := NormalizeKodik(found[0])
	if !ok {
		return nil, nil
	}
	return payload, nil
}

func verdictFresh(verdict store.Verdict) bool {
	if verdict.Version != verdictVersion {
		return false
	}
	checked, err := time.Parse(isoLayout, verdict.CheckedAt)
	if err != nil {
		return false
	}
	return time.Since(checked) < verdictTTL
}

func newVerdict(key string, payloads []Payload) *store.Verdict {
	if key == "" {
		return nil
	}
	if len(payloads) == 0 {
		return &store.Verdict{Key: key, Status: verdictMissing, Payload: []byte("[]"), CheckedAt: NowISO(), Version: verdictVersion}
	}

	raw, err := json.Marshal(payloads)
	if err != nil {
		return nil
	}
	return &store.Verdict{Key: key, Status: verdictFound, Payload: raw, CheckedAt: NowISO(), Version: verdictVersion}
}

func decodePayloads(raw []byte) ([]Payload, error) {
	var payloads []Payload
	if err := json.Unmarshal(raw, &payloads); err != nil {
		return nil, err
	}
	return payloads, nil
}

type Availability struct {
	Available bool
	Providers []string
	Key       string
	KPID      *float64
	IMDBID    *string
}

func (s *Service) CheckAvailability(ctx context.Context, kind Kind, kpID, tmdbID, shikimoriID *float64, imdbID *string, title string, year *int) (Availability, error) {
	item := candidate{
		Kind:        kind,
		KPID:        kpID,
		TMDBID:      tmdbID,
		ShikimoriID: shikimoriID,
		IMDBID:      imdbID,
		Title:       title,
		Year:        year,
	}

	resolved := s.resolveAll(ctx, []candidate{item})
	if len(resolved) == 0 {
		return Availability{}, nil
	}

	card := resolved[0].card(NowISO())
	result := Availability{
		Available: card.Available,
		Key:       card.Key,
		KPID:      card.KPID,
		IMDBID:    card.IMDBID,
	}
	for _, payload := range resolved[0].payloads {
		result.Providers = append(result.Providers, payload.Provider)
	}
	return result, nil
}

func (s *Service) AvailabilityByTMDB(ctx context.Context, ids []float64) (map[float64]store.SearchHit, error) {
	return s.repo.DocsByTMDB(ctx, ids)
}

func (s *Service) AvailabilityByKeys(ctx context.Context, keys []string) (map[string]store.SearchHit, error) {
	return s.repo.DocsByKeys(ctx, keys)
}
