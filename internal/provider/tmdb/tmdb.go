package tmdb

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"openruntimes/handler/internal/platform/httpx"
)

const (
	DefaultBaseURL = "https://api.themoviedb.org/3"
	ImageBaseURL   = "https://image.tmdb.org/t/p/w500"
	requestTimeout = 8 * time.Second
	language       = "ru-RU"
)

type Result struct {
	ID            float64   `json:"id"`
	MediaType     string    `json:"media_type"`
	Title         string    `json:"title"`
	Name          string    `json:"name"`
	OriginalTitle string    `json:"original_title"`
	OriginalName  string    `json:"original_name"`
	Overview      string    `json:"overview"`
	ReleaseDate   string    `json:"release_date"`
	FirstAirDate  string    `json:"first_air_date"`
	VoteAverage   float64   `json:"vote_average"`
	VoteCount     float64   `json:"vote_count"`
	Popularity    float64   `json:"popularity"`
	PosterPath    string    `json:"poster_path"`
	BackdropPath  string    `json:"backdrop_path"`
	Language      string    `json:"original_language"`
	GenreIDs      []float64 `json:"genre_ids"`
}

func (r Result) Kind() string {
	if r.MediaType == "tv" {
		return "tv"
	}
	return "movie"
}

func (r Result) TitleText() string {
	for _, value := range []string{r.Title, r.Name} {
		if value != "" {
			return value
		}
	}
	return ""
}

func (r Result) OriginalTitleText() string {
	for _, value := range []string{r.OriginalTitle, r.OriginalName} {
		if value != "" {
			return value
		}
	}
	return ""
}

func (r Result) Date() string {
	if r.ReleaseDate != "" {
		return r.ReleaseDate
	}
	return r.FirstAirDate
}

func (r Result) Year() *int {
	date := r.Date()
	if len(date) < 4 {
		return nil
	}
	year, err := strconv.Atoi(date[:4])
	if err != nil {
		return nil
	}
	return &year
}

func (r Result) Poster() *string {
	if r.PosterPath == "" {
		return nil
	}
	path := ImageBaseURL + r.PosterPath
	return &path
}

type Client struct {
	http   *httpx.Client
	Token  string
	APIKey string
	Base   string
}

func New(apiKey, token, baseURL string) *Client {
	base := strings.TrimRight(baseURL, "/")
	if base == "" {
		base = DefaultBaseURL
	}
	return &Client{http: httpx.New(), APIKey: apiKey, Token: token, Base: base}
}

type listResponse struct {
	Results []Result `json:"results"`
}

func (c *Client) Search(ctx context.Context, query, media string, page int) ([]Result, error) {
	endpoint := "/search/multi"
	switch media {
	case "movie":
		endpoint = "/search/movie"
	case "tv":
		endpoint = "/search/tv"
	}

	values := listValues(page)
	values.Set("query", query)
	values.Set("include_adult", "false")

	return c.fetch(ctx, endpoint, values, media)
}

func (c *Client) Popular(ctx context.Context, media string, page int) ([]Result, error) {
	return c.fetch(ctx, "/"+media+"/popular", listValues(page), media)
}

func (c *Client) TopRated(ctx context.Context, media string, page int) ([]Result, error) {
	return c.fetch(ctx, "/"+media+"/top_rated", listValues(page), media)
}

func (c *Client) Trending(ctx context.Context, media, window string, page int) ([]Result, error) {
	return c.fetch(ctx, "/trending/"+media+"/"+window, listValues(page), media)
}

func (c *Client) DiscoverKoreanTV(ctx context.Context, sortBy string, page int) ([]Result, error) {
	values := listValues(page)
	values.Set("with_origin_country", "KR")
	values.Set("sort_by", sortBy)
	values.Set("vote_count.gte", "100")

	return c.fetch(ctx, "/discover/tv", values, "tv")
}

func listValues(page int) url.Values {
	if page < 1 {
		page = 1
	}
	values := url.Values{}
	values.Set("language", language)
	values.Set("page", strconv.Itoa(page))
	return values
}

func (c *Client) ExternalIMDB(ctx context.Context, media string, id float64) (*string, error) {
	prefix := "/movie/"
	if media == "tv" {
		prefix = "/tv/"
	}

	var payload struct {
		IMDBID string `json:"imdb_id"`
	}
	endpoint := prefix + strconv.FormatFloat(id, 'f', 0, 64) + "/external_ids"
	if err := c.get(ctx, endpoint, url.Values{}, &payload); err != nil {
		return nil, err
	}
	if payload.IMDBID == "" {
		return nil, nil
	}
	return &payload.IMDBID, nil
}

func (c *Client) get(ctx context.Context, endpoint string, values url.Values, out any) error {
	headers := map[string]string{}
	if c.Token != "" {
		headers["Authorization"] = "Bearer " + c.Token
	} else {
		values.Set("api_key", c.APIKey)
	}

	request := httpx.Request{URL: c.Base + endpoint + "?" + values.Encode(), Timeout: requestTimeout, Headers: headers}
	return c.http.FetchJSON(ctx, request, out)
}

func (c *Client) fetch(ctx context.Context, endpoint string, values url.Values, media string) ([]Result, error) {
	var payload listResponse
	if err := c.get(ctx, endpoint, values, &payload); err != nil {
		return nil, err
	}

	results := make([]Result, 0, len(payload.Results))
	for _, result := range payload.Results {
		if result.MediaType == "person" || result.TitleText() == "" {
			continue
		}
		if result.MediaType == "" {
			result.MediaType = media
		}
		results = append(results, result)
	}
	return results, nil
}
