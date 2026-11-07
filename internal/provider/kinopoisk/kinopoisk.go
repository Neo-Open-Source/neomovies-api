package kinopoisk

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"openruntimes/handler/internal/platform/httpx"
)

const (
	DefaultBaseURL = "https://kinopoiskapiunofficial.tech/api/v2.1"
	requestTimeout = 8 * time.Second
)

type Result struct {
	FilmID          float64 `json:"filmId"`
	NameRU          string  `json:"nameRu"`
	NameEN          string  `json:"nameEn"`
	Type            string  `json:"type"`
	Year            string  `json:"year"`
	Description     string  `json:"description"`
	Rating          string  `json:"rating"`
	RatingVoteCount float64 `json:"ratingVoteCount"`
	RatingIMDB      string  `json:"ratingImdb"`
	IMDBID          string  `json:"imdbId"`
	PosterURL       string  `json:"posterUrl"`
	Genres          []struct {
		Genre string `json:"genre"`
	} `json:"genres"`
	Countries []struct {
		Country string `json:"country"`
	} `json:"countries"`
}

func (r Result) Title() string {
	for _, value := range []string{r.NameRU, r.NameEN} {
		if value != "" {
			return value
		}
	}
	return ""
}

func (r Result) OriginalTitle() string {
	for _, value := range []string{r.NameEN, r.NameRU} {
		if value != "" {
			return value
		}
	}
	return ""
}

func (r Result) YearValue() *int {
	if len(r.Year) < 4 {
		return nil
	}
	year, err := strconv.Atoi(r.Year[:4])
	if err != nil || year < 1880 || year > 2200 {
		return nil
	}
	return &year
}

func (r Result) RatingValue() *float64 {
	value, err := strconv.ParseFloat(r.Rating, 64)
	if err != nil || value <= 0 {
		return nil
	}
	return &value
}

func (r Result) PosterValue() *string {
	if r.PosterURL == "" {
		return nil
	}
	url := r.PosterURL
	return &url
}

func (r Result) CountryNames() []string {
	names := make([]string, 0, len(r.Countries))
	for _, country := range r.Countries {
		names = append(names, country.Country)
	}
	return names
}

func (r Result) GenreNames() []string {
	names := make([]string, 0, len(r.Genres))
	for _, genre := range r.Genres {
		names = append(names, genre.Genre)
	}
	return names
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

type searchResponse struct {
	Films []Result `json:"films"`
}

func (c *Client) Search(ctx context.Context, query string, page int) ([]Result, error) {
	if page < 1 {
		page = 1
	}

	values := url.Values{}
	values.Set("keyword", query)
	values.Set("page", strconv.Itoa(page))

	var payload searchResponse
	request := httpx.Request{
		URL:     c.Base + "/films/search-by-keyword?" + values.Encode(),
		Timeout: requestTimeout,
		Headers: map[string]string{"X-API-KEY": c.Token},
	}
	if err := c.http.FetchJSON(ctx, request, &payload); err != nil {
		return nil, err
	}
	return payload.Films, nil
}

type Film struct {
	KinopoiskID   float64 `json:"kinopoiskId"`
	IMDBID        string  `json:"imdbId"`
	NameRU        string  `json:"nameRu"`
	NameEN        string  `json:"nameEn"`
	NameOriginal  string  `json:"nameOriginal"`
	Year          float64 `json:"year"`
	Type          string  `json:"type"`
	PosterURL     string  `json:"posterUrl"`
	PosterPreview string  `json:"posterUrlPreview"`
	RatingKP      float64 `json:"ratingKinopoisk"`
	RatingIMDB    float64 `json:"ratingImdb"`
	Genres        []struct {
		Genre string `json:"genre"`
	} `json:"genres"`
	Countries []struct {
		Country string `json:"country"`
	} `json:"countries"`
}

func (f Film) Title() string {
	for _, value := range []string{f.NameRU, f.NameEN, f.NameOriginal} {
		if value != "" {
			return value
		}
	}
	return ""
}

func (f Film) CountryNames() []string {
	names := make([]string, 0, len(f.Countries))
	for _, country := range f.Countries {
		names = append(names, country.Country)
	}
	return names
}

func (f Film) GenreNames() []string {
	names := make([]string, 0, len(f.Genres))
	for _, genre := range f.Genres {
		names = append(names, genre.Genre)
	}
	return names
}

type collectionResponse struct {
	Total      float64 `json:"total"`
	TotalPages float64 `json:"totalPages"`
	Items      []Film  `json:"items"`
}

func (c *Client) Collection(ctx context.Context, collectionType string, page int) ([]Film, float64, error) {
	values := url.Values{}
	values.Set("type", collectionType)
	values.Set("page", strconv.Itoa(max(page, 1)))

	return c.films(ctx, "/films/collections", values)
}

func (c *Client) FilmsByFilter(ctx context.Context, params map[string]string, page int) ([]Film, float64, error) {
	values := url.Values{}
	values.Set("page", strconv.Itoa(max(page, 1)))
	for key, value := range params {
		values.Set(key, value)
	}

	return c.films(ctx, "/films", values)
}

func (c *Client) films(ctx context.Context, endpoint string, values url.Values) ([]Film, float64, error) {
	var payload collectionResponse
	request := httpx.Request{
		URL:     c.filmsBase() + endpoint + "?" + values.Encode(),
		Timeout: requestTimeout,
		Headers: map[string]string{"X-API-KEY": c.Token},
	}
	if err := c.http.FetchJSON(ctx, request, &payload); err != nil {
		return nil, 0, err
	}
	return payload.Items, payload.Total, nil
}

func (c *Client) filmsBase() string {
	base := c.Base
	if strings.Contains(base, "/v2.1") {
		return strings.Replace(base, "/v2.1", "/v2.2", 1)
	}
	return base
}
