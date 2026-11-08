package catalog

import (
	"context"

	"openruntimes/handler/internal/platform/jsonx"
	"strconv"
	"strings"
	"time"

	"openruntimes/handler/internal/provider/shikimori"
	"openruntimes/handler/internal/provider/tmdb"
	"openruntimes/handler/internal/store"
)

const (
	genreCacheTTL      = 24 * time.Hour
	genreCacheLimit    = 8
	keywordCacheTTL    = 24 * time.Hour
	keywordCacheLimit  = 500
	discoverCacheTTL   = 5 * time.Minute
	discoverCacheLimit = 300
	studioCacheTTL     = 24 * time.Hour
	studioCacheLimit   = 2
	companyCacheTTL    = 24 * time.Hour
	companyCacheLimit  = 500
)

type DiscoverParams struct {
	Kind   Kind
	List   string
	Genre  string
	Tag    string
	Studio string
	Page   int
	Limit  int
}

// Discover powers "popular by genre/tag": TMDB discovery with live availability,
// so results never claim a title is missing just because it is not in the feed index.
func (s *Service) Discover(ctx context.Context, params DiscoverParams) (*SearchResult, error) {
	page := max(1, params.Page)
	empty := &SearchResult{Items: []Card{}, Page: page, GeneratedAt: jsonx.Ptr(NowISO())}
	if s.tmdb == nil {
		return empty, nil
	}

	cacheKey := string(params.Kind) + "|" + params.List + "|" + params.Genre + "|" + params.Tag + "|" + params.Studio + "|" + strconv.Itoa(page)
	if cached, ok := s.discover.Get(cacheKey); ok {
		return cached, nil
	}

	media := "movie"
	if params.Kind != KindMovie {
		media = "tv"
	}

	values := map[string]string{"sort_by": "popularity.desc"}
	if params.List == ListTop {
		values["sort_by"] = "vote_average.desc"
		values["vote_count.gte"] = "200"
	}

	switch params.Kind {
	case KindAnime:
		values["with_genres"] = "16"
		values["with_origin_country"] = "JP"
	case KindDorama:
		values["with_origin_country"] = "KR"
	}

	if genre := strings.TrimSpace(params.Genre); genre != "" {
		id, err := s.genreID(ctx, media, genre)
		if err != nil {
			return nil, err
		}
		if id == nil {
			return empty, nil
		}
		formatted := strconv.FormatFloat(*id, 'f', 0, 64)
		if params.Kind == KindAnime {
			values["with_genres"] = "16," + formatted
		} else {
			values["with_genres"] = formatted
		}
	}

	if studio := strings.TrimSpace(params.Studio); studio != "" {
		if params.Kind == KindAnime {
			return s.animeStudioPage(ctx, params, studio, page, cacheKey)
		}
		id, err := s.companyID(ctx, studio)
		if err != nil {
			return nil, err
		}
		if id == nil {
			return empty, nil
		}
		formatted := strconv.FormatFloat(*id, 'f', 0, 64)
		if media == "tv" {
			values["with_networks"] = formatted
		} else {
			values["with_companies"] = formatted
		}
	}

	if tag := strings.TrimSpace(params.Tag); tag != "" {
		id, err := s.keywordID(ctx, tag)
		if err != nil {
			return nil, err
		}
		if id == nil {
			return empty, nil
		}
		values["with_keywords"] = strconv.FormatFloat(*id, 'f', 0, 64)
	}

	found, err := s.tmdb.Discover(ctx, media, values, page)
	if err != nil {
		return nil, err
	}
	if len(found.Results) == 0 && values["with_networks"] != "" {
		companies := values["with_networks"]
		delete(values, "with_networks")
		values["with_companies"] = companies
		found, err = s.tmdb.Discover(ctx, media, values, page)
		if err != nil {
			return nil, err
		}
	}

	// TMDB discover rows carry no media_type, so the requested kind is authoritative.
	candidates := convert(found.Results, candidateFromTMDB)
	for index := range candidates {
		candidates[index].Kind = params.Kind
	}

	items := buildOrderedCards(s.resolveAll(ctx, candidates))
	s.saveCards(items)
	result := &SearchResult{Items: items, Page: int(found.Page), TotalPages: int(found.TotalPages), TotalResults: int(found.TotalResults), GeneratedAt: jsonx.Ptr(NowISO())}
	s.discover.Set(cacheKey, result)
	return result, nil
}

func (s *Service) saveCards(cards []Card) {
	now := NowISO()
	docs := make([]store.SearchDoc, 0, len(cards))
	for _, card := range cards {
		if !indexableCard(card) {
			continue
		}
		docs = append(docs, SearchDoc(card, now))
	}
	if err := s.saveSearchDocs(context.Background(), docs); err != nil {
		s.logger.Warn("discover index save failed", "err", err.Error())
	}
}

func (s *Service) genreID(ctx context.Context, media, value string) (*float64, error) {
	if numeric, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil && numeric > 0 {
		return &numeric, nil
	}

	list, err := s.genreList(ctx, media)
	if err != nil {
		return nil, err
	}
	if id := s.matchGenre(list, value); id != nil {
		return id, nil
	}

	// TMDB keeps Romance and Soap outside the tv genre list, yet tv shows still
	// carry those ids; fall back to the movie dictionary before giving up.
	other := "tv"
	if media == "tv" {
		other = "movie"
	}
	fallback, err := s.genreList(ctx, other)
	if err != nil {
		return nil, err
	}
	return s.matchGenre(fallback, value), nil
}

func (s *Service) genreList(ctx context.Context, media string) ([]tmdb.Genre, error) {
	if cached, ok := s.genres.Get(media); ok {
		return cached, nil
	}
	found, err := s.tmdb.Genres(ctx, media)
	if err != nil {
		return nil, err
	}
	s.genres.Set(media, found)
	return found, nil
}

func (s *Service) matchGenre(list []tmdb.Genre, value string) *float64 {
	wanted := CanonicalGenre(value)
	if wanted == "" {
		return nil
	}
	for _, genre := range list {
		if CanonicalGenre(genre.Name) == wanted {
			id := genre.ID
			return &id
		}
	}
	return nil
}

func (s *Service) keywordID(ctx context.Context, name string) (*float64, error) {
	key := NormalizeText(name)
	if cached, ok := s.keywords.Get(key); ok {
		if cached <= 0 {
			return nil, nil
		}
		return &cached, nil
	}

	found, err := s.tmdb.KeywordID(ctx, name)
	if err != nil {
		return nil, err
	}
	if found == nil {
		s.keywords.Set(key, 0)
		return nil, nil
	}
	s.keywords.Set(key, *found)
	return found, nil
}

func (c Card) HasGenre(value string) bool {
	wanted := CanonicalGenre(value)
	if wanted == "" {
		return false
	}
	for _, genre := range c.Genres {
		if CanonicalGenre(genre) == wanted {
			return true
		}
	}
	return false
}

func (c Card) HasTag(value string) bool {
	wanted := NormalizeText(value)
	if wanted == "" {
		return false
	}
	for _, tag := range c.Tags {
		if NormalizeText(tag) == wanted {
			return true
		}
	}
	return false
}

func matchesFilters(card Card, genre, tag, studio string) bool {
	if genre != "" && !card.HasGenre(genre) {
		return false
	}
	if tag != "" && !card.HasTag(tag) {
		return false
	}
	if studio != "" && !card.HasStudio(studio) {
		return false
	}
	return true
}

func (c Card) HasStudio(value string) bool {
	wanted := NormalizeText(value)
	if wanted == "" {
		return false
	}
	for _, studio := range c.Studios {
		if NormalizeText(studio) == wanted {
			return true
		}
	}
	return false
}

func (s *Service) animeStudioPage(ctx context.Context, params DiscoverParams, studio string, page int, cacheKey string) (*SearchResult, error) {
	empty := &SearchResult{Items: []Card{}, Page: page, GeneratedAt: jsonx.Ptr(NowISO())}
	if s.shikimori == nil {
		return empty, nil
	}

	studios, err := s.shikimoriStudios(ctx)
	if err != nil {
		return nil, err
	}
	match := matchStudio(studios, studio)
	if match == nil {
		return empty, nil
	}

	found, err := s.shikimori.ByStudio(ctx, match.ID, page, 20)
	if err != nil {
		return nil, err
	}

	items := buildOrderedCards(s.resolveAll(ctx, convert(found, candidateFromShikimori)))
	if params.Genre != "" || params.Tag != "" {
		filtered := items[:0]
		for _, card := range items {
			if matchesFilters(card, params.Genre, params.Tag, "") {
				filtered = append(filtered, card)
			}
		}
		items = filtered
	}
	s.saveCards(items)

	result := &SearchResult{
		Items:        items,
		Page:         page,
		TotalPages:   page,
		TotalResults: (page-1)*20 + len(items),
		GeneratedAt:  jsonx.Ptr(NowISO()),
	}
	if len(items) == 20 {
		result.TotalPages = page + 1
	}
	s.discover.Set(cacheKey, result)
	return result, nil
}

func (s *Service) shikimoriStudios(ctx context.Context) ([]shikimori.Studio, error) {
	if cached, ok := s.studios.Get("all"); ok {
		return cached, nil
	}
	found, err := s.shikimori.Studios(ctx)
	if err != nil {
		return nil, err
	}
	s.studios.Set("all", found)
	return found, nil
}

func matchStudio(studios []shikimori.Studio, value string) *shikimori.Studio {
	wanted := NormalizeText(value)
	if wanted == "" {
		return nil
	}

	for index, studio := range studios {
		if NormalizeText(studio.Name) == wanted || NormalizeText(studio.FilteredName) == wanted {
			return &studios[index]
		}
	}
	for index, studio := range studios {
		if studio.Real && (strings.Contains(NormalizeText(studio.Name), wanted) || strings.Contains(NormalizeText(studio.FilteredName), wanted)) {
			return &studios[index]
		}
	}
	return nil
}

func (s *Service) companyID(ctx context.Context, name string) (*float64, error) {
	key := NormalizeText(name)
	if cached, ok := s.companies.Get(key); ok {
		if cached <= 0 {
			return nil, nil
		}
		return &cached, nil
	}

	id, err := s.tmdb.CompanyID(ctx, name)
	if err != nil {
		return nil, err
	}
	if id == nil {
		s.companies.Set(key, 0)
		return nil, nil
	}
	s.companies.Set(key, *id)
	return id, nil
}
