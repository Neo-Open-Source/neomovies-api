package shikimori

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"openruntimes/handler/internal/platform/httpx"
)

const (
	DefaultEndpoint = "https://shikimori.one/api/animes"
	UserAgent       = "NeoWatch/4.0 (+https://api.neome.uk)"
	requestTimeout  = 8 * time.Second
)

type Genre struct {
	ID      float64 `json:"id"`
	Name    string  `json:"name"`
	Russian string  `json:"russian"`
	Kind    string  `json:"kind"`
}

type Result struct {
	ID       float64  `json:"id"`
	Name     string   `json:"name"`
	Russian  string   `json:"russian"`
	Kind     string   `json:"kind"`
	Score    string   `json:"score"`
	Status   string   `json:"status"`
	AiredOn  string   `json:"aired_on"`
	English  []string `json:"english"`
	Japanese []string `json:"japanese"`
	Genres   []Genre  `json:"genres"`
	Image    struct {
		Original string `json:"original"`
		Preview  string `json:"preview"`
	} `json:"image"`
}

func (r Result) GenreNames() []string {
	names := make([]string, 0, len(r.Genres))
	for _, genre := range r.Genres {
		if genre.Kind != "" && genre.Kind != "genre" {
			continue
		}
		if genre.Name != "" {
			names = append(names, genre.Name)
		}
	}
	return names
}

func (r Result) Title() string {
	if r.Russian != "" {
		return r.Russian
	}
	return r.Name
}

func (r Result) Year() *int {
	if len(r.AiredOn) < 4 {
		return nil
	}
	year, err := strconv.Atoi(r.AiredOn[:4])
	if err != nil || year < 1880 {
		return nil
	}
	return &year
}

func (r Result) Rating() *float64 {
	value, err := strconv.ParseFloat(r.Score, 64)
	if err != nil || value <= 0 {
		return nil
	}
	return &value
}

func (r Result) Poster() *string {
	if r.Image.Original == "" {
		return nil
	}
	poster := r.Image.Original
	return &poster
}

type Client struct {
	http     *httpx.Client
	Endpoint string
}

func New(endpoint string) *Client {
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	return &Client{http: httpx.New(), Endpoint: endpoint}
}

func (c *Client) Search(ctx context.Context, query string, page, limit int) ([]Result, error) {
	values := pageValues(page, limit)
	values.Set("search", query)
	return c.fetch(ctx, values)
}

func (c *Client) Ranking(ctx context.Context, order string, page, limit int) ([]Result, error) {
	values := pageValues(page, limit)
	values.Set("order", order)
	return c.fetch(ctx, values)
}

type Studio struct {
	ID           float64 `json:"id"`
	Name         string  `json:"name"`
	FilteredName string  `json:"filtered_name"`
	Real         bool    `json:"real"`
}

func (c *Client) Studios(ctx context.Context) ([]Studio, error) {
	var studios []Studio
	request := httpx.Request{
		URL:     c.apiBase() + "/studios",
		Timeout: requestTimeout,
		Headers: map[string]string{"User-Agent": UserAgent},
	}
	if err := c.http.FetchJSON(ctx, request, &studios); err != nil {
		return nil, err
	}
	return studios, nil
}

func (c *Client) ByStudio(ctx context.Context, studioID float64, page, limit int) ([]Result, error) {
	values := pageValues(page, limit)
	values.Set("studio", strconv.FormatFloat(studioID, 'f', 0, 64))
	values.Set("order", "popularity")
	return c.fetch(ctx, values)
}

type Character struct {
	ID      float64 `json:"id"`
	Name    string  `json:"name"`
	Russian string  `json:"russian"`
	Image   struct {
		Original string `json:"original"`
		Preview  string `json:"preview"`
	} `json:"image"`
}

type CharacterRole struct {
	Character Character `json:"character"`
	Roles     []string  `json:"roles"`
	Person    *struct {
		ID      float64 `json:"id"`
		Name    string  `json:"name"`
		Russian string  `json:"russian"`
	} `json:"person"`
}

func (c *Client) Anime(ctx context.Context, animeID float64) (Result, error) {
	var result Result
	request := httpx.Request{
		URL:     c.apiBase() + "/animes/" + strconv.FormatFloat(animeID, 'f', 0, 64),
		Timeout: requestTimeout,
		Headers: map[string]string{"User-Agent": UserAgent},
	}
	if err := c.http.FetchJSON(ctx, request, &result); err != nil {
		return Result{}, err
	}
	return result, nil
}

func (c *Client) Characters(ctx context.Context, animeID float64) ([]CharacterRole, error) {
	var roles []CharacterRole
	request := httpx.Request{
		URL:     c.apiBase() + "/animes/" + strconv.FormatFloat(animeID, 'f', 0, 64) + "/roles",
		Timeout: requestTimeout,
		Headers: map[string]string{"User-Agent": UserAgent},
	}
	if err := c.http.FetchJSON(ctx, request, &roles); err != nil {
		return nil, err
	}
	return roles, nil
}

func (c *Client) apiBase() string {
	return strings.TrimSuffix(c.Endpoint, "/animes")
}

func pageValues(page, limit int) url.Values {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 50 {
		limit = 20
	}

	values := url.Values{}
	values.Set("page", strconv.Itoa(page))
	values.Set("limit", strconv.Itoa(limit))
	return values
}

func (c *Client) fetch(ctx context.Context, values url.Values) ([]Result, error) {
	var results []Result
	request := httpx.Request{
		URL:     c.Endpoint + "?" + values.Encode(),
		Timeout: requestTimeout,
		Headers: map[string]string{"User-Agent": UserAgent},
	}
	if err := c.http.FetchJSON(ctx, request, &results); err != nil {
		return nil, err
	}

	filtered := make([]Result, 0, len(results))
	for _, result := range results {
		if strings.TrimSpace(result.Name) == "" && strings.TrimSpace(result.Russian) == "" {
			continue
		}
		filtered = append(filtered, result)
	}
	return filtered, nil
}
