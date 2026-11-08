package catalog

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"openruntimes/handler/internal/platform/jsonx"
	"openruntimes/handler/internal/provider/kodik"
)

const (
	browseTargetItems    = 60
	browseMaxAllohaPages = 2
	browseMaxKodikPages  = 5
	browseCacheTTL       = 5 * time.Minute
	browseCacheLimit     = 200

	BrowseDefaultSort  = "views_count"
	BrowseCacheControl = "public, max-age=120, stale-while-revalidate=600"
)

var BrowseSorts = []string{
	"views_count",
	"kinopoisk_rating",
	"imdb_rating",
	"shikimori_rating",
	"updated_at",
	"created_at",
}

var kodikTypesByKind = map[Kind]string{
	KindAnime:  "anime-serial,anime",
	KindDorama: "foreign-serial",
}

func IsBrowseSort(value string) bool {
	return slices.Contains(BrowseSorts, value)
}

type BrowseCursor struct {
	AllohaPage int
	KodikNext  *string
}

type BrowsePage struct {
	Items      []Card  `json:"items"`
	NextCursor *string `json:"nextCursor"`
	HasMore    bool    `json:"hasMore"`
}

type BrowseParams struct {
	Cursor string
	Sort   string
	Kind   *Kind
}

func (s *Service) Browse(ctx context.Context, params BrowseParams) (*BrowsePage, error) {
	sort := params.Sort
	if sort == "" {
		sort = BrowseDefaultSort
	}
	cursor := DecodeBrowseCursor(params.Cursor)

	cacheKey := fmt.Sprintf("%d|%s|%s|%s", cursor.AllohaPage, derefString(cursor.KodikNext), sort, kindString(params.Kind))
	if page, ok := s.browse.Get(cacheKey); ok {
		return page, nil
	}

	var (
		allohaCards []Card
		allohaPage  int
		kodikCards  []Card
		kodikToken  *string
	)

	group, groupCtx := errgroup.WithContext(ctx)
	if cursor.AllohaPage > 0 {
		group.Go(func() error {
			var err error
			allohaCards, allohaPage, err = s.collectAlloha(groupCtx, cursor.AllohaPage, params.Kind)
			return err
		})
	}

	if exhausted(cursor.KodikNext) {
		kodikToken = jsonx.Ptr("")
	} else {
		group.Go(func() error {
			var err error
			kodikCards, kodikToken, err = s.collectKodik(groupCtx, cursor.KodikNext, sort, params.Kind)
			return err
		})
	}

	if err := group.Wait(); err != nil {
		return nil, err
	}

	items := uniqueCards(interleave(allohaCards, kodikCards), params.Kind)
	items = s.fillFromIndex(ctx, items)
	items = s.fillShikimoriGenres(ctx, items)
	hasMore := allohaPage > 0 || derefString(kodikToken) != ""

	page := &BrowsePage{Items: items, HasMore: hasMore}
	if hasMore {
		page.NextCursor = jsonx.Ptr(EncodeBrowseCursor(BrowseCursor{AllohaPage: allohaPage, KodikNext: kodikToken}))
	}

	s.browse.Set(cacheKey, page)
	return page, nil
}

func (s *Service) collectAlloha(ctx context.Context, startPage int, kind *Kind) ([]Card, int, error) {
	payloads := newPayloadList()
	page := startPage
	nextPage := startPage

	for fetched := 0; page > 0 && fetched < browseMaxAllohaPages && payloads.len() < browseTargetItems; fetched++ {
		result, err := s.alloha.List(ctx, page)
		if err != nil {
			return nil, 0, err
		}
		for _, item := range result.Items {
			if payload, ok := NormalizeAlloha(item); ok {
				payloads.add(payload, kind)
			}
		}
		nextPage = result.NextPage
		page = nextPage
	}

	return cardsFromPayloads(payloads.list()), nextPage, nil
}

func (s *Service) collectKodik(ctx context.Context, startToken *string, sort string, kind *Kind) ([]Card, *string, error) {
	payloads := newPayloadList()
	token := startToken
	nextToken := startToken

	types := ""
	if kind != nil {
		types = kodikTypesByKind[*kind]
	}

	for fetched := 0; !exhausted(token) && fetched < browseMaxKodikPages && payloads.len() < browseTargetItems; fetched++ {
		result, err := s.kodik.List(ctx, kodik.PageOptions{NextToken: derefString(token), Sort: sort, Types: types})
		if err != nil {
			return nil, nil, err
		}
		for _, item := range result.Items {
			if payload, ok := NormalizeKodik(item); ok {
				payloads.add(payload, kind)
			}
		}

		next := result.NextToken
		nextToken = &next
		token = nextToken
	}

	return cardsFromPayloads(payloads.list()), nextToken, nil
}

func (s *Service) fillFromIndex(ctx context.Context, cards []Card) []Card {
	keys := make([]string, 0, len(cards))
	for _, card := range cards {
		if len(card.Genres) == 0 {
			keys = append(keys, card.Key)
		}
	}
	if len(keys) == 0 {
		return cards
	}

	hits, err := s.repo.DocsByKeys(ctx, keys)
	if err != nil {
		return cards
	}
	for index := range cards {
		if len(cards[index].Genres) > 0 {
			continue
		}
		hit, ok := hits[cards[index].Key]
		if !ok {
			continue
		}
		var stored Card
		if json.Unmarshal(hit.Payload, &stored) != nil {
			continue
		}
		if len(stored.Genres) > 0 {
			cards[index].Genres = stored.Genres
			cards[index].GenresRu = stored.GenresRu
		}
		if len(cards[index].Tags) == 0 && len(stored.Tags) > 0 {
			cards[index].Tags = stored.Tags
			cards[index].TagsRu = stored.TagsRu
		}
	}
	return cards
}

func (s *Service) fillShikimoriGenres(ctx context.Context, cards []Card) []Card {
	if s.shikimori == nil {
		return cards
	}

	var mu sync.Mutex
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(6)
	for index := range cards {
		if len(cards[index].Genres) > 0 || cards[index].ShikimoriID == nil {
			continue
		}
		index := index
		group.Go(func() error {
			result, err := s.shikimori.Anime(groupCtx, *cards[index].ShikimoriID)
			if err != nil {
				return nil
			}
			genres := CanonicalGenres(result.GenreNames())
			if len(genres) == 0 {
				return nil
			}
			mu.Lock()
			cards[index].Genres = genres
			cards[index].GenresRu = LocalizedNames(genres)
			mu.Unlock()
			return nil
		})
	}
	_ = group.Wait()
	return cards
}

func uniqueCards(cards []Card, kind *Kind) []Card {
	seenKeys := map[string]bool{}
	seenTitles := map[string]bool{}

	unique := []Card{}
	for _, card := range cards {
		if kind != nil && card.Kind != *kind {
			continue
		}
		if !IsDisplayable(card) {
			continue
		}

		title := string(card.Kind) + ":" + strings.ToLower(card.Title) + ":" + yearKey(card.Year)
		if seenKeys[card.Key] || seenTitles[title] {
			continue
		}

		seenKeys[card.Key] = true
		seenTitles[title] = true
		unique = append(unique, card)
	}

	return unique
}

func interleave(groups ...[]Card) []Card {
	longest := 0
	for _, group := range groups {
		longest = max(longest, len(group))
	}

	merged := []Card{}
	for index := 0; index < longest; index++ {
		for _, group := range groups {
			if index < len(group) {
				merged = append(merged, group[index])
			}
		}
	}

	return merged
}

func EncodeBrowseCursor(cursor BrowseCursor) string {
	kodikNext := "null"
	if cursor.KodikNext != nil {
		kodikNext = strconv.Quote(*cursor.KodikNext)
	}
	body := `{"a":` + strconv.Itoa(cursor.AllohaPage) + `,"k":` + kodikNext + "}"
	return base64.RawURLEncoding.EncodeToString([]byte(body))
}

func DecodeBrowseCursor(value string) BrowseCursor {
	if value == "" {
		return BrowseCursor{AllohaPage: 1}
	}

	normalized := strings.NewReplacer("-", "+", "_", "/").Replace(value)
	if pad := len(normalized) % 4; pad != 0 {
		normalized += strings.Repeat("=", 4-pad)
	}
	decoded, err := base64.StdEncoding.DecodeString(normalized)
	if err != nil {
		return BrowseCursor{AllohaPage: 1}
	}

	var payload struct {
		A *float64 `json:"a"`
		K *string  `json:"k"`
	}
	if err := json.Unmarshal(decoded, &payload); err != nil {
		return BrowseCursor{AllohaPage: 1}
	}

	page := 1
	if payload.A != nil && *payload.A >= 0 {
		page = int(*payload.A)
	}

	return BrowseCursor{AllohaPage: page, KodikNext: payload.K}
}

func exhausted(token *string) bool {
	return token != nil && *token == ""
}

func kindString(kind *Kind) string {
	if kind == nil {
		return ""
	}
	return string(*kind)
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
