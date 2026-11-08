package calendar

import (
	"context"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"openruntimes/handler/internal/cache"
	"openruntimes/handler/internal/catalog"
	"openruntimes/handler/internal/platform/httpx"
	"openruntimes/handler/internal/platform/jsonx"
	"openruntimes/handler/internal/provider/tmdb"
)

const (
	defaultLimit = 200
	maxLimit     = 500
	windowDays   = 14
	cacheTTL     = 10 * time.Minute
	requestTime  = 15 * time.Second
)

type Service struct {
	http     *httpx.Client
	tmdb     *tmdb.Client
	catalog  *catalog.Service
	animeURL string
	anime    *cache.Memory[[]Item]
	tmdbList *cache.Memory[[]Item]
}

func New(animeURL string, tmdbClient *tmdb.Client, catalogService *catalog.Service) *Service {
	return &Service{
		http:     httpx.New(),
		tmdb:     tmdbClient,
		catalog:  catalogService,
		animeURL: animeURL,
		anime:    cache.NewMemory[[]Item](cacheTTL, 1),
		tmdbList: cache.NewMemory[[]Item](cacheTTL, 16),
	}
}

type Query struct {
	Kind  string
	From  *string
	To    *string
	Page  int
	Limit int
}

type Item struct {
	Provider        string   `json:"provider"`
	Kind            string   `json:"kind"`
	Event           string   `json:"event"`
	ID              string   `json:"id"`
	TMDBID          *float64 `json:"tmdbId"`
	Title           string   `json:"title"`
	TitleOriginal   *string  `json:"titleOriginal"`
	Poster          *string  `json:"poster"`
	Season          *float64 `json:"season"`
	Episode         *float64 `json:"episode"`
	AirsAt          string   `json:"airsAt"`
	DurationMinutes *float64 `json:"durationMinutes"`
	Status          *string  `json:"status"`
	EpisodesTotal   *float64 `json:"episodesTotal"`
	EpisodesAired   *float64 `json:"episodesAired"`
	Country         *string  `json:"country"`
	CatalogKey      *string  `json:"catalogKey"`
	Available       bool     `json:"available"`
}

type Result struct {
	Source       string `json:"source"`
	GeneratedAt  string `json:"generatedAt"`
	Items        []Item `json:"items"`
	Page         int    `json:"page"`
	TotalPages   int    `json:"totalPages"`
	TotalResults int    `json:"totalResults"`
}

type animeEntry struct {
	NextEpisode   *float64 `json:"next_episode"`
	NextEpisodeAt *string  `json:"next_episode_at"`
	Duration      *float64 `json:"duration"`
	Status        *string  `json:"status"`
	Episodes      *float64 `json:"episodes"`
	EpisodesAired *float64 `json:"episodes_aired"`
	Anime         struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Russian string `json:"russian"`
		Image   struct {
			Original string `json:"original"`
		} `json:"image"`
	} `json:"anime"`
}

func (s *Service) Get(ctx context.Context, query Query) (Result, error) {
	page := max(1, query.Page)
	limit := query.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	limit = min(limit, maxLimit)

	anime, err := s.animeItems(ctx)
	if err != nil {
		anime = nil
	}

	from := parseBoundary(query.From, false)
	to := parseBoundary(query.To, true)

	movie, tv, dorama := []Item{}, []Item{}, []Item{}
	if query.Kind == "" || query.Kind == "movie" {
		movie = s.cachedList(ctx, "movie", from, to, s.tmdbMovies)
	}
	if query.Kind == "" || query.Kind == "tv" {
		tv = s.cachedList(ctx, "tv", from, to, s.tmdbTV)
	}
	if query.Kind == "" || query.Kind == "dorama" {
		dorama = s.cachedList(ctx, "dorama", from, to, s.tmdbDorama)
	}

	items := filterKind(append(append(append(anime, movie...), tv...), dorama...), query.Kind)
	items = filterWindow(items, from, to)

	sort.SliceStable(items, func(i, j int) bool {
		left, right := dayOf(items[i].AirsAt), dayOf(items[j].AirsAt)
		if left != right {
			return left < right
		}
		if providerRank(items[i].Provider) != providerRank(items[j].Provider) {
			return providerRank(items[i].Provider) < providerRank(items[j].Provider)
		}
		if items[i].AirsAt != items[j].AirsAt {
			return items[i].AirsAt < items[j].AirsAt
		}
		return items[i].Title < items[j].Title
	})
	items = dedupe(items)
	s.attachAvailability(ctx, items)
	items = slices.DeleteFunc(items, func(item Item) bool { return item.CatalogKey == nil })

	total := len(items)
	start := (page - 1) * limit
	if start > total {
		start = total
	}
	end := min(start+limit, total)
	window := items[start:end]

	totalPages := 0
	if total > 0 {
		totalPages = (total + limit - 1) / limit
	}

	source := "mixed"
	if query.Kind == "anime" {
		source = "kodik"
	}
	if query.Kind == "movie" || query.Kind == "tv" || query.Kind == "dorama" {
		source = "tmdb"
	}

	return Result{
		Source:       source,
		GeneratedAt:  catalog.NowISO(),
		Items:        window,
		Page:         page,
		TotalPages:   totalPages,
		TotalResults: total,
	}, nil
}

func (s *Service) animeItems(ctx context.Context) ([]Item, error) {
	if cached, ok := s.anime.Get("anime"); ok {
		return cached, nil
	}
	if s.animeURL == "" {
		return nil, nil
	}

	var entries []animeEntry
	if err := s.http.FetchJSON(ctx, httpx.Request{URL: s.animeURL, Timeout: requestTime}, &entries); err != nil {
		return nil, err
	}

	items := make([]Item, 0, len(entries))
	for _, entry := range entries {
		if entry.NextEpisodeAt == nil || entry.Anime.ID == "" {
			continue
		}
		title := firstFilled(entry.Anime.Russian, entry.Anime.Name)
		if title == "" || !catalog.IsLocalizedText(title) {
			continue
		}

		country := "JP"
		key := catalog.ShikimoriKey(parseFloat(entry.Anime.ID))
		items = append(items, Item{
			Provider:        "kodik",
			Kind:            "anime",
			Event:           "episode",
			ID:              entry.Anime.ID,
			Title:           title,
			TitleOriginal:   text(entry.Anime.Name),
			Poster:          text(entry.Anime.Image.Original),
			Episode:         entry.NextEpisode,
			AirsAt:          *entry.NextEpisodeAt,
			DurationMinutes: entry.Duration,
			Status:          entry.Status,
			EpisodesTotal:   entry.Episodes,
			EpisodesAired:   entry.EpisodesAired,
			Country:         &country,
			CatalogKey:      &key,
		})
	}

	s.anime.Set("anime", items)
	return items, nil
}

func (s *Service) tmdbMovies(ctx context.Context, from, to *time.Time) []Item {
	page, err := s.tmdb.DiscoverMoviesBetween(ctx, dateString(from), dateString(to), 1)
	if err != nil {
		return nil
	}

	items := make([]Item, 0, len(page.Results))
	for _, result := range page.Results {
		date := result.ReleaseDate
		if date == "" || tmdbJunk(result) {
			continue
		}
		items = append(items, Item{
			Provider:      "tmdb",
			Kind:          "movie",
			Event:         "release",
			ID:            strconv.FormatFloat(result.ID, 'f', 0, 64),
			TMDBID:        jsonx.Ptr(result.ID),
			Title:         result.TitleText(),
			TitleOriginal: text(result.OriginalTitleText()),
			Poster:        result.Poster(),
			AirsAt:        date,
		})
	}
	return items
}

func (s *Service) tmdbTV(ctx context.Context, from, to *time.Time) []Item {
	page, err := s.tmdb.DiscoverTVBetween(ctx, dateString(from), dateString(to), 1)
	if err != nil {
		return nil
	}

	items := make([]Item, 0, len(page.Results))
	for _, result := range page.Results {
		if tmdbJunk(result) {
			continue
		}

		item := Item{
			Provider:      "tmdb",
			Kind:          "tv",
			Event:         "premiere",
			ID:            strconv.FormatFloat(result.ID, 'f', 0, 64),
			TMDBID:        jsonx.Ptr(result.ID),
			Title:         result.TitleText(),
			TitleOriginal: text(result.OriginalTitleText()),
			Poster:        result.Poster(),
			Season:        jsonx.Ptr(1.0),
			Episode:       jsonx.Ptr(1.0),
			AirsAt:        result.FirstAirDate,
		}

		if next, nextErr := s.tmdb.NextEpisode(ctx, result.ID); nextErr == nil && next != nil && next.AirDate != "" {
			item.Event = "episode"
			item.AirsAt = next.AirDate
			item.Season = jsonx.Ptr(next.SeasonNumber)
			item.Episode = jsonx.Ptr(next.EpisodeNumber)
		}
		items = append(items, item)
	}
	return items
}

func (s *Service) tmdbDorama(ctx context.Context, from, to *time.Time) []Item {
	items := []Item{}
	seen := map[float64]bool{}

	premieres, err := s.tmdb.Discover(ctx, "tv", map[string]string{
		"sort_by":             "popularity.desc",
		"first_air_date.gte":  dateString(from),
		"first_air_date.lte":  dateString(to),
		"with_origin_country": "KR",
	}, 1)
	if err == nil {
		for _, result := range premieres.Results {
			if result.ID <= 0 || tmdbJunk(result) {
				continue
			}
			seen[result.ID] = true
			items = append(items, Item{
				Provider:      "tmdb",
				Kind:          "dorama",
				Event:         "premiere",
				ID:            strconv.FormatFloat(result.ID, 'f', 0, 64),
				TMDBID:        jsonx.Ptr(result.ID),
				Title:         result.TitleText(),
				TitleOriginal: text(result.OriginalTitleText()),
				Poster:        result.Poster(),
				Season:        jsonx.Ptr(1.0),
				Episode:       jsonx.Ptr(1.0),
				AirsAt:        result.FirstAirDate,
				Country:       text("KR"),
			})
		}
	}

	ongoing := []tmdb.Result{}
	for page := 1; page <= 2; page++ {
		found, err := s.tmdb.Discover(ctx, "tv", map[string]string{
			"sort_by":             "popularity.desc",
			"with_origin_country": "KR",
			"with_status":         "0",
		}, page)
		if err != nil {
			break
		}
		for _, result := range found.Results {
			if result.ID > 0 && !seen[result.ID] && !tmdbJunk(result) {
				seen[result.ID] = true
				ongoing = append(ongoing, result)
			}
		}
	}

	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(6)
	var mu sync.Mutex
	for _, result := range ongoing {
		result := result
		group.Go(func() error {
			next, err := s.tmdb.NextEpisode(groupCtx, result.ID)
			if err != nil || next == nil || next.AirDate == "" {
				return nil
			}

			item := Item{
				Provider:      "tmdb",
				Kind:          "dorama",
				Event:         "episode",
				ID:            strconv.FormatFloat(result.ID, 'f', 0, 64),
				TMDBID:        jsonx.Ptr(result.ID),
				Title:         result.TitleText(),
				TitleOriginal: text(result.OriginalTitleText()),
				Poster:        result.Poster(),
				Season:        jsonx.Ptr(next.SeasonNumber),
				Episode:       jsonx.Ptr(next.EpisodeNumber),
				AirsAt:        next.AirDate,
				Country:       text("KR"),
			}
			mu.Lock()
			items = append(items, item)
			mu.Unlock()
			return nil
		})
	}
	_ = group.Wait()
	return items
}

func (s *Service) cachedList(
	ctx context.Context,
	kind string,
	from, to *time.Time,
	load func(context.Context, *time.Time, *time.Time) []Item,
) []Item {
	key := kind + "|" + dateString(from) + "|" + dateString(to)
	if cached, ok := s.tmdbList.Get(key); ok {
		return cached
	}
	items := load(ctx, from, to)
	s.tmdbList.Set(key, items)
	return items
}

func dateString(value *time.Time) string {
	if value == nil {
		return ""
	}
	return value.UTC().Format("2006-01-02")
}

func dayOf(value string) string {
	if len(value) >= 10 {
		return value[:10]
	}
	return value
}

func providerRank(provider string) int {
	if provider == "kodik" {
		return 0
	}
	return 1
}

// Same title on the same day is one release; the list is already sorted with
// Kodik first, so its richer entry survives.
func dedupe(items []Item) []Item {
	seen := make(map[string]bool, len(items))
	out := items[:0]
	for _, item := range items {
		key := strings.ToLower(strings.TrimSpace(item.Title)) + "|" + dayOf(item.AirsAt)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, item)
	}
	return out
}

var nonScriptedTVGenres = map[float64]bool{
	10763: true, // news
	10764: true, // reality
	10766: true, // soap
	10767: true, // talk
}

func tmdbJunk(result tmdb.Result) bool {
	if result.PosterPath == "" || !catalog.IsLocalizedText(result.TitleText()) {
		return true
	}
	for _, id := range result.GenreIDs {
		if nonScriptedTVGenres[id] {
			return true
		}
	}
	return false
}

func (s *Service) attachAvailability(ctx context.Context, items []Item) {
	keys := []string{}
	ids := []float64{}
	for _, item := range items {
		if item.CatalogKey != nil {
			keys = append(keys, *item.CatalogKey)
		}
		if item.TMDBID != nil {
			ids = append(ids, *item.TMDBID)
		}
	}

	byKey, err := s.catalog.AvailabilityByKeys(ctx, keys)
	if err != nil {
		byKey = nil
	}
	byTMDB, err := s.catalog.AvailabilityByTMDB(ctx, ids)
	if err != nil {
		byTMDB = nil
	}

	for index := range items {
		if items[index].CatalogKey != nil {
			if hit, ok := byKey[*items[index].CatalogKey]; ok {
				items[index].Available = hit.Available
				continue
			}
		}
		if items[index].TMDBID != nil {
			if hit, ok := byTMDB[*items[index].TMDBID]; ok {
				items[index].Available = hit.Available
				key := hit.Key
				items[index].CatalogKey = &key
			}
		}
	}
}

func filterKind(items []Item, kind string) []Item {
	if kind == "" {
		return items
	}
	filtered := make([]Item, 0, len(items))
	for _, item := range items {
		if item.Kind == kind {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func filterWindow(items []Item, from, to *time.Time) []Item {
	filtered := make([]Item, 0, len(items))
	for _, item := range items {
		airsAt, err := time.Parse(time.RFC3339, item.AirsAt)
		if err != nil {
			airsAt, err = time.Parse("2006-01-02", item.AirsAt)
		}
		if err != nil {
			continue
		}
		if from != nil && airsAt.Before(*from) {
			continue
		}
		if to != nil && airsAt.After(*to) {
			continue
		}
		filtered = append(filtered, item)
	}
	return filtered
}

func parseBoundary(value *string, endOfDay bool) *time.Time {
	if value != nil && *value != "" {
		if moment, err := time.Parse(time.RFC3339, *value); err == nil {
			return &moment
		}
		if moment, err := time.Parse("2006-01-02", *value); err == nil {
			if endOfDay {
				moment = moment.Add(24*time.Hour - time.Nanosecond)
			}
			return &moment
		}
	}

	now := time.Now().UTC().Truncate(24 * time.Hour)
	if endOfDay {
		horizon := now.AddDate(0, 0, windowDays)
		return &horizon
	}
	return &now
}

func text(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func firstFilled(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func parseFloat(value string) float64 {
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0
	}
	return parsed
}
