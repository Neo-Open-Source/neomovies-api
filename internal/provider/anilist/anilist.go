package anilist

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"openruntimes/handler/internal/platform/httpx"
)

const (
	DefaultEndpoint = "https://graphql.anilist.co"
	requestTimeout  = 8 * time.Second
)

const (
	SortPopularity = "POPULARITY_DESC"
	SortScore      = "SCORE_DESC"
)

const mediaFields = `id idMal title { romaji english native } startDate { year } averageScore popularity coverImage { large } description(asHtml: false) genres tags { name rank isMediaSpoiler }`

const searchQuery = `query ($search: String, $page: Int, $perPage: Int) {
  Page(page: $page, perPage: $perPage) {
    media(search: $search, type: ANIME, sort: SEARCH_MATCH) { ` + mediaFields + ` }
  }
}`

const topQuery = `query ($page: Int, $perPage: Int, $sort: [MediaSort]) {
  Page(page: $page, perPage: $perPage) {
    media(type: ANIME, sort: $sort, isAdult: false) { ` + mediaFields + ` }
  }
}`

type Media struct {
	ID    float64 `json:"id"`
	IDMal float64 `json:"idMal"`
	Title struct {
		Romaji  string `json:"romaji"`
		English string `json:"english"`
		Native  string `json:"native"`
	} `json:"title"`
	StartDate struct {
		Year  float64 `json:"year"`
		Month float64 `json:"month"`
		Day   float64 `json:"day"`
	} `json:"startDate"`
	AverageScore float64 `json:"averageScore"`
	Popularity   float64 `json:"popularity"`
	CoverImage   struct {
		Large string `json:"large"`
	} `json:"coverImage"`
	Description string   `json:"description"`
	Genres      []string `json:"genres"`
	Tags        []struct {
		Name           string  `json:"name"`
		Rank           float64 `json:"rank"`
		IsMediaSpoiler bool    `json:"isMediaSpoiler"`
	} `json:"tags"`
}

func (m Media) TitleText() string {
	for _, value := range []string{m.Title.English, m.Title.Romaji, m.Title.Native} {
		if value != "" {
			return value
		}
	}
	return ""
}

func (m Media) Date() string {
	if m.StartDate.Year < 1880 || m.StartDate.Year > 2200 {
		return ""
	}
	month := int(m.StartDate.Month)
	day := int(m.StartDate.Day)
	if month < 1 || month > 12 {
		month = 1
	}
	if day < 1 || day > 31 {
		day = 1
	}
	return fmt.Sprintf("%04d-%02d-%02d", int(m.StartDate.Year), month, day)
}

func (m Media) Year() *int {
	if m.StartDate.Year < 1880 || m.StartDate.Year > 2200 {
		return nil
	}
	year := int(m.StartDate.Year)
	return &year
}

func (m Media) Rating() *float64 {
	if m.AverageScore <= 0 {
		return nil
	}
	rating := m.AverageScore / 10
	return &rating
}

func (m Media) Poster() *string {
	if m.CoverImage.Large == "" {
		return nil
	}
	url := m.CoverImage.Large
	return &url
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

type graphQLResponse struct {
	Data struct {
		Page struct {
			Media []Media `json:"media"`
		} `json:"Page"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

func (c *Client) Search(ctx context.Context, query string, page, perPage int) ([]Media, error) {
	return c.execute(ctx, searchQuery, map[string]any{
		"search":  query,
		"page":    clampPage(page),
		"perPage": clampPerPage(perPage),
	})
}

func (c *Client) Top(ctx context.Context, sort string, page, perPage int) ([]Media, error) {
	return c.execute(ctx, topQuery, map[string]any{
		"sort":    []string{sort},
		"page":    clampPage(page),
		"perPage": clampPerPage(perPage),
	})
}

func (c *Client) execute(ctx context.Context, query string, variables map[string]any) ([]Media, error) {
	body, err := json.Marshal(map[string]any{"query": query, "variables": variables})
	if err != nil {
		return nil, err
	}

	var payload graphQLResponse
	request := httpx.Request{
		Method:  "POST",
		URL:     c.Endpoint,
		Timeout: requestTimeout,
		Headers: map[string]string{"Content-Type": "application/json"},
		Body:    body,
	}
	if err := c.http.FetchJSON(ctx, request, &payload); err != nil {
		return nil, err
	}
	if len(payload.Errors) > 0 {
		return nil, &httpx.Error{Kind: "AniListError", Status: 502, Msg: payload.Errors[0].Message, URL: c.Endpoint}
	}
	return payload.Data.Page.Media, nil
}

func clampPage(page int) int {
	if page < 1 {
		return 1
	}
	return page
}

func clampPerPage(perPage int) int {
	if perPage < 1 || perPage > 50 {
		return 20
	}
	return perPage
}
