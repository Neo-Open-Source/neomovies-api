package catalog

import (
	"context"

	"encoding/json"
	"openruntimes/handler/internal/platform/jsonx"
	"slices"
	"strconv"
	"strings"
	"time"

	"openruntimes/handler/internal/store"
)

const (
	searchDefaultLimit     = 20
	searchMaxLimit         = 50
	searchCacheTTL         = 5 * time.Minute
	searchCacheLimit       = 200
	searchTimeout          = 15 * time.Second
	kodikSearchLimit       = 20
	resolveConcurrency     = 4
	availabilityCacheTTL   = 10 * time.Minute
	availabilityCacheLimit = 5000
	verdictTTL             = 24 * time.Hour

	verdictFound   = "found"
	verdictMissing = "missing"
	verdictVersion = 5

	SearchCacheControl = "public, s-maxage=300, stale-while-revalidate=600"
)

type SearchParams struct {
	Query  string
	Kind   *Kind
	Genre  string
	Tag    string
	Studio string
	Page   int
	Limit  int
}

type SearchResult struct {
	Items        []Card  `json:"items"`
	Page         int     `json:"page"`
	TotalPages   int     `json:"totalPages"`
	TotalResults int     `json:"totalResults"`
	GeneratedAt  *string `json:"generatedAt"`
}

func (s *Service) SearchIndex(ctx context.Context, params SearchParams) (*SearchResult, error) {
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

	cacheKey := strings.Join([]string{"idx", query, params.Genre, params.Tag, params.Studio, strconv.Itoa(page), strconv.Itoa(limit), kindString(params.Kind)}, "|")
	if cached, ok := s.index.Get(cacheKey); ok {
		return cached, nil
	}

	tokens := SearchTokens(query)
	hits, err := s.repo.SearchDocs(ctx, tokens, NormalizeText(query), kindString(params.Kind), limit, (page-1)*limit)
	if err != nil {
		return nil, err
	}

	items := make([]Card, 0, len(hits))
	for _, hit := range hits {
		var card Card
		if err := json.Unmarshal(hit.Payload, &card); err != nil {
			continue
		}
		card = NormalizeCard(card)
		if IsNoisyCard(card) {
			continue
		}
		items = append(items, card)
	}

	items = DedupeCards(items)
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
	result := &SearchResult{Items: items, Page: page, TotalPages: totalPages, TotalResults: len(items), GeneratedAt: jsonx.Ptr(NowISO())}

	s.index.Set(cacheKey, result)
	return result, nil
}

func SearchTokens(query string) []string {
	tokens := []string{}
	for _, token := range strings.Split(NormalizeText(query), " ") {
		if len([]rune(token)) >= 2 {
			tokens = append(tokens, token)
		}
	}
	return UniqueStrings(tokens)
}

func SearchDoc(card Card, updatedAt string) store.SearchDoc {
	payload, err := json.Marshal(card)
	if err != nil {
		payload = []byte("{}")
	}

	titles := []string{card.Title}
	if card.TitleOriginal != nil {
		titles = append(titles, *card.TitleOriginal)
	}
	titles = append(titles, card.Aliases...)

	// Keep each title's token order: phrase checks must match an alias as a
	// contiguous run even when its words repeat another title's words.
	terms := []string{}
	for _, title := range titles {
		terms = append(terms, SearchTokens(title)...)
	}
	for _, genre := range card.Genres {
		terms = append(terms, SearchTokens(genre)...)
	}
	for _, genre := range card.GenresRu {
		terms = append(terms, SearchTokens(genre)...)
	}
	for _, tag := range card.Tags {
		terms = append(terms, SearchTokens(tag)...)
	}
	for _, tag := range card.TagsRu {
		terms = append(terms, SearchTokens(tag)...)
	}

	return store.SearchDoc{
		Key:         card.Key,
		TMDBID:      card.TMDBID,
		Kind:        string(card.Kind),
		Title:       NormalizeText(card.Title),
		Terms:       terms,
		Votes:       valueOr(card.Votes, 0),
		Available:   card.Available,
		Payload:     payload,
		UpdatedAt:   updatedAt,
		ReleaseDate: card.ReleaseDate,
	}
}

func relevance(card Card, query string) float64 {
	wanted := NormalizeText(query)
	if wanted == "" {
		return 0
	}

	titles := []string{}
	for _, title := range cardTitles(card) {
		titles = append(titles, NormalizeText(title))
	}
	haystack := strings.Join(titles, " ")
	tokens := queryTokens(query)

	base := 20.0
	switch {
	case slices.ContainsFunc(titles, func(title string) bool { return title == wanted }):
		base = 120
	case slices.ContainsFunc(titles, func(title string) bool { return strings.HasPrefix(title, wanted) }):
		base = 90
	case slices.ContainsFunc(titles, func(title string) bool { return strings.Contains(title, wanted) }):
		base = 60
	}

	score := base
	if len(tokens) > 0 {
		hits := 0
		for _, token := range tokens {
			if strings.Contains(haystack, token) {
				hits++
			}
		}
		score += float64(hits) / float64(len(tokens)) * 30
	}

	score += min(10, valueOr(card.Votes, 0)/10_000)
	score += min(5, valueOr(card.Rating, 0)) / 5

	return score
}

func cardTitles(card Card) []string {
	titles := []string{card.Title}
	if card.TitleOriginal != nil {
		titles = append(titles, *card.TitleOriginal)
	}
	return titles
}

func queryTokens(query string) []string {
	tokens := []string{}
	for _, token := range strings.Split(NormalizeText(query), " ") {
		if len([]rune(token)) >= 3 {
			tokens = append(tokens, token)
		}
	}
	return tokens
}

func valueOr(value *float64, fallback float64) float64 {
	if value == nil {
		return fallback
	}
	return *value
}
