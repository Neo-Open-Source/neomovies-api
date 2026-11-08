package kodik

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"openruntimes/handler/internal/platform/httpx"
	"openruntimes/handler/internal/platform/jsonx"
)

const (
	DefaultBaseURL = "https://kodik-api.com"
	PageLimit      = 100
	requestTimeout = 10 * time.Second
)

type Translation struct {
	ID    *float64
	Title *string
	Type  *string
	Text  *string
}

func (t *Translation) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			return err
		}
		*t = Translation{Text: &text}
		return nil
	}

	var raw struct {
		ID    *float64 `json:"id"`
		Title *string  `json:"title"`
		Type  *string  `json:"type"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*t = Translation{ID: raw.ID, Title: raw.Title, Type: raw.Type}
	return nil
}

type MaterialData struct {
	Title             *string      `json:"title"`
	TitleEN           *string      `json:"title_en"`
	AnimeTitle        *string      `json:"anime_title"`
	AnimePosterURL    *string      `json:"anime_poster_url"`
	PosterURL         *string      `json:"poster_url"`
	AllGenres         []string     `json:"all_genres"`
	AnimeGenres       []string     `json:"anime_genres"`
	MyDramaListTags   []string     `json:"mydramalist_tags"`
	Genres            []string     `json:"genres"`
	Countries         []string     `json:"countries"`
	AnimeStudios      []string     `json:"anime_studios"`
	AllStatus         *string      `json:"all_status"`
	AnimeStatus       *string      `json:"anime_status"`
	Description       *string      `json:"description"`
	AnimeDescription  *string      `json:"anime_description"`
	EpisodesTotal     jsonx.Number `json:"episodes_total"`
	KinopoiskRating   jsonx.Number `json:"kinopoisk_rating"`
	KinopoiskVotes    jsonx.Number `json:"kinopoisk_votes"`
	IMDBRating        jsonx.Number `json:"imdb_rating"`
	IMDBVotes         jsonx.Number `json:"imdb_votes"`
	ShikimoriRating   jsonx.Number `json:"shikimori_rating"`
	ShikimoriVotes    jsonx.Number `json:"shikimori_votes"`
	MyDramaListRating jsonx.Number `json:"mydramalist_rating"`
	MyDramaListVotes  jsonx.Number `json:"mydramalist_votes"`
	RatingMPAA        *string      `json:"rating_mpaa"`
	MinimalAge        jsonx.Number `json:"minimal_age"`
}

type RawItem struct {
	ID            *string       `json:"id"`
	Title         *string       `json:"title"`
	TitleOrig     *string       `json:"title_orig"`
	OtherTitle    *string       `json:"other_title"`
	Year          jsonx.Number  `json:"year"`
	Type          *string       `json:"type"`
	Quality       *string       `json:"quality"`
	Translation   *Translation  `json:"translation"`
	Link          *string       `json:"link"`
	LastSeason    jsonx.Number  `json:"last_season"`
	LastEpisode   jsonx.Number  `json:"last_episode"`
	EpisodesCount jsonx.Number  `json:"episodes_count"`
	KinopoiskID   jsonx.Number  `json:"kinopoisk_id"`
	IMDBID        *string       `json:"imdb_id"`
	ShikimoriID   jsonx.Number  `json:"shikimori_id"`
	CreatedAt     *string       `json:"created_at"`
	UpdatedAt     *string       `json:"updated_at"`
	MaterialData  *MaterialData `json:"material_data"`
}

type PageOptions struct {
	NextToken string
	Sort      string
	Types     string
}

type Page struct {
	Items     []RawItem
	NextToken string
}

type SearchOptions struct {
	Title       string
	KinopoiskID *float64
	ShikimoriID *float64
	IMDBID      *string
	Limit       int
}

type Client struct {
	http  *httpx.Client
	Token string
	Base  string
}

func New(token, baseURL string) *Client {
	base := strings.TrimRight(baseURL, "/")
	if base == "" {
		base = DefaultBaseURL
	}
	return &Client{http: httpx.New(), Token: token, Base: base}
}

type listResponse struct {
	Results  []RawItem `json:"results"`
	NextPage *string   `json:"next_page"`
	Error    *string   `json:"error"`
}

func (c *Client) List(ctx context.Context, options PageOptions) (*Page, error) {
	if c.Token == "" {
		return nil, errors.New("KODIK_TOKEN is not configured")
	}

	sort := options.Sort
	if sort == "" {
		sort = "updated_at"
	}

	values := url.Values{}
	values.Set("token", c.Token)
	values.Set("limit", strconv.Itoa(PageLimit))
	values.Set("sort", sort)
	if options.Types != "" {
		values.Set("types", options.Types)
	}
	values.Set("with_material_data", "true")
	if options.NextToken != "" {
		values.Set("next", options.NextToken)
	}

	var payload listResponse
	if err := c.fetch(ctx, c.Base+"/list?"+values.Encode(), &payload); err != nil {
		return nil, err
	}
	if payload.Error != nil {
		return nil, errors.New("Kodik list failed: " + *payload.Error)
	}

	return &Page{Items: payload.Results, NextToken: nextToken(payload.NextPage)}, nil
}

func (c *Client) Search(ctx context.Context, options SearchOptions) ([]RawItem, error) {
	if c.Token == "" {
		return nil, errors.New("KODIK_TOKEN is not configured")
	}

	limit := options.Limit
	if limit <= 0 || limit > PageLimit {
		limit = 1
	}

	values := url.Values{}
	values.Set("token", c.Token)
	values.Set("title", options.Title)
	if options.KinopoiskID != nil {
		values.Set("kinopoisk_id", jsonx.Format(*options.KinopoiskID))
	}
	if options.ShikimoriID != nil {
		values.Set("shikimori_id", jsonx.Format(*options.ShikimoriID))
	}
	if options.IMDBID != nil && *options.IMDBID != "" {
		values.Set("imdb_id", *options.IMDBID)
	}
	values.Set("limit", strconv.Itoa(limit))
	values.Set("with_material_data", "true")

	var payload listResponse
	if err := c.fetch(ctx, c.Base+"/search?"+values.Encode(), &payload); err != nil {
		return nil, err
	}
	if payload.Error != nil {
		return nil, errors.New("Kodik search failed: " + *payload.Error)
	}

	return payload.Results, nil
}

func (c *Client) fetch(ctx context.Context, endpoint string, out any) error {
	return c.http.FetchJSON(ctx, httpx.Request{URL: endpoint, Timeout: requestTimeout}, out)
}

func nextToken(nextPage *string) string {
	if nextPage == nil {
		return ""
	}
	parsed, err := url.Parse(*nextPage)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(parsed.Query().Get("next"))
}

type PlaylistEpisode struct {
	Number int
	Link   string
}

type PlaylistSeason struct {
	Number   int
	Link     *string
	Episodes []PlaylistEpisode
}

type PlaylistTranslation struct {
	ID      *float64
	Title   *string
	Type    *string
	Link    *string
	Seasons []PlaylistSeason
}

type PlaylistResult struct {
	ID            string
	Type          string
	Link          *string
	Title         string
	TitleOrig     *string
	Year          *int
	LastSeason    *float64
	LastEpisode   *float64
	EpisodesCount *float64
	Quality       *string
	KinopoiskID   *float64
	IMDBID        *string
	ShikimoriID   *float64
	Translations  []PlaylistTranslation
}

type Playlist struct {
	Total   int
	Results []PlaylistResult
}

type rawSeason struct {
	Link     *string            `json:"link"`
	Episodes map[string]*string `json:"episodes"`
}

type rawPlaylistItem struct {
	ID            *string              `json:"id"`
	Type          *string              `json:"type"`
	Link          *string              `json:"link"`
	Title         *string              `json:"title"`
	TitleOrig     *string              `json:"title_orig"`
	Translation   *Translation         `json:"translation"`
	Year          jsonx.Number         `json:"year"`
	LastSeason    jsonx.Number         `json:"last_season"`
	LastEpisode   jsonx.Number         `json:"last_episode"`
	EpisodesCount jsonx.Number         `json:"episodes_count"`
	KinopoiskID   jsonx.Number         `json:"kinopoisk_id"`
	IMDBID        *string              `json:"imdb_id"`
	ShikimoriID   jsonx.Number         `json:"shikimori_id"`
	Quality       *string              `json:"quality"`
	Seasons       map[string]rawSeason `json:"seasons"`
}

func (c *Client) Playlist(ctx context.Context, idType, id string) (*Playlist, error) {
	if c.Token == "" {
		return nil, errors.New("KODIK_TOKEN is not configured")
	}

	values := url.Values{}
	values.Set("token", c.Token)
	values.Set(idType, id)
	values.Set("limit", strconv.Itoa(PageLimit))
	values.Set("with_seasons", "true")
	values.Set("with_episodes", "true")

	var payload struct {
		Results []rawPlaylistItem `json:"results"`
		Total   *float64          `json:"total"`
		Error   *string           `json:"error"`
	}
	if err := c.http.FetchJSON(ctx, httpx.Request{Method: "POST", URL: c.Base + "/search?" + values.Encode(), Timeout: requestTimeout}, &payload); err != nil {
		return nil, err
	}
	if payload.Error != nil {
		return nil, errors.New("Kodik playlist failed: " + *payload.Error)
	}

	total := 0
	if payload.Total != nil {
		total = int(*payload.Total)
	}
	return &Playlist{Total: total, Results: normalizePlaylist(payload.Results)}, nil
}

type playlistGroups map[float64]*PlaylistTranslation

func normalizePlaylist(raw []rawPlaylistItem) []PlaylistResult {
	byID := map[string]*PlaylistResult{}
	groups := map[string]playlistGroups{}

	for _, item := range raw {
		if item.ID == nil {
			continue
		}
		id := *item.ID

		result, ok := byID[id]
		if !ok {
			result = &PlaylistResult{
				ID:            id,
				Type:          stringOr(item.Type, "unknown"),
				Link:          item.Link,
				Title:         firstNonEmpty(item.Title, item.TitleOrig, item.ID),
				TitleOrig:     item.TitleOrig,
				Year:          intPointer(item.Year),
				LastSeason:    positivePointer(item.LastSeason),
				LastEpisode:   positivePointer(item.LastEpisode),
				EpisodesCount: positivePointer(item.EpisodesCount),
				Quality:       item.Quality,
				KinopoiskID:   positivePointer(item.KinopoiskID),
				IMDBID:        item.IMDBID,
				ShikimoriID:   positivePointer(item.ShikimoriID),
				Translations:  []PlaylistTranslation{},
			}
			byID[id] = result
			groups[id] = playlistGroups{}
		}

		translation := item.Translation
		if translation == nil || translation.ID == nil {
			continue
		}

		group, ok := groups[id][*translation.ID]
		if !ok {
			group = &PlaylistTranslation{
				ID:      translation.ID,
				Title:   translation.Title,
				Type:    translation.Type,
				Link:    item.Link,
				Seasons: []PlaylistSeason{},
			}
			groups[id][*translation.ID] = group
		}
		if group.Link == nil {
			group.Link = item.Link
		}

		for key, season := range item.Seasons {
			number := parseInt(key)
			target := seasonTarget(group, number, season.Link)
			for episodeKey, link := range season.Episodes {
				if link == nil || *link == "" {
					continue
				}
				target.Episodes = append(target.Episodes, PlaylistEpisode{Number: parseInt(episodeKey), Link: httpsLink(*link)})
			}
		}
	}

	results := make([]PlaylistResult, 0, len(byID))
	for id, result := range byID {
		for _, group := range groups[id] {
			for index := range group.Seasons {
				sortEpisodes(group.Seasons[index].Episodes)
			}
			sortSeasons(group.Seasons)
			result.Translations = append(result.Translations, *group)
		}
		results = append(results, *result)
	}
	sortResults(results)
	return results
}

func seasonTarget(group *PlaylistTranslation, number int, link *string) *PlaylistSeason {
	for index := range group.Seasons {
		if group.Seasons[index].Number == number {
			if group.Seasons[index].Link == nil {
				group.Seasons[index].Link = link
			}
			return &group.Seasons[index]
		}
	}
	group.Seasons = append(group.Seasons, PlaylistSeason{Number: number, Link: link, Episodes: []PlaylistEpisode{}})
	return &group.Seasons[len(group.Seasons)-1]
}

func httpsLink(value string) string {
	if strings.HasPrefix(value, "//") {
		return "https:" + value
	}
	return value
}

func parseInt(value string) int {
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	return parsed
}

func intPointer(value jsonx.Number) *int {
	year, ok := value.Year()
	if !ok {
		return nil
	}
	return &year
}

func positivePointer(value jsonx.Number) *float64 {
	positive, ok := value.Positive()
	if !ok {
		return nil
	}
	return &positive
}

func stringOr(value *string, fallback string) string {
	if value == nil || *value == "" {
		return fallback
	}
	return *value
}

func firstNonEmpty(values ...*string) string {
	for _, value := range values {
		if value != nil && *value != "" {
			return *value
		}
	}
	return ""
}

func sortSeasons(seasons []PlaylistSeason) {
	sort.SliceStable(seasons, func(i, j int) bool { return seasons[i].Number < seasons[j].Number })
}

func sortEpisodes(episodes []PlaylistEpisode) {
	sort.SliceStable(episodes, func(i, j int) bool { return episodes[i].Number < episodes[j].Number })
}

func sortResults(results []PlaylistResult) {
	sort.SliceStable(results, func(i, j int) bool {
		left, right := results[i], results[j]
		leftSeason, rightSeason := valueOr(left.LastSeason, 0), valueOr(right.LastSeason, 0)
		if leftSeason != rightSeason {
			return leftSeason < rightSeason
		}
		return left.Title < right.Title
	})
}

func valueOr(value *float64, fallback float64) float64 {
	if value == nil {
		return fallback
	}
	return *value
}
