package alloha

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/semaphore"

	"openruntimes/handler/internal/platform/httpx"
	"openruntimes/handler/internal/platform/jsonx"
)

const (
	DefaultBaseURL = "https://api.apbugall.org/"
	requestTimeout = 10 * time.Second
)

type TranslationLink struct {
	Translation *string `json:"translation"`
	Name        *string `json:"name"`
	Quality     *string `json:"quality"`
	Iframe      *string `json:"iframe"`
	Adv         *bool   `json:"adv"`
	Date        *string `json:"date"`
	UHD         *bool   `json:"uhd"`
	LGBT        *bool   `json:"lgbt"`
}

type EpisodeLink struct {
	Iframe      *string                    `json:"iframe"`
	Episode     jsonx.Number               `json:"episode"`
	Translation map[string]TranslationLink `json:"translation"`
}

type SeasonLink struct {
	Iframe   *string                `json:"iframe"`
	Season   jsonx.Number           `json:"season"`
	Episodes map[string]EpisodeLink `json:"episodes"`
}

type RawItem struct {
	Name              *string                    `json:"name"`
	OriginalName      *string                    `json:"original_name"`
	Year              jsonx.Number               `json:"year"`
	CategoryID        jsonx.Number               `json:"category_id"`
	Category          jsonx.Number               `json:"category"`
	Genre             *string                    `json:"genre"`
	Country           *string                    `json:"country"`
	Poster            *string                    `json:"poster"`
	Quality           *string                    `json:"quality"`
	Translation       *string                    `json:"translation"`
	Description       *string                    `json:"description"`
	RatingKP          jsonx.Number               `json:"rating_kp"`
	RatingIMDB        jsonx.Number               `json:"rating_imdb"`
	LastSeason        jsonx.Number               `json:"last_season"`
	LastEpisode       jsonx.Number               `json:"last_episode"`
	KinopoiskID       jsonx.Number               `json:"id_kp"`
	IMDBID            *string                    `json:"id_imdb"`
	TMDBID            jsonx.Number               `json:"id_tmdb"`
	TokenMovie        *string                    `json:"token_movie"`
	Date              *string                    `json:"date"`
	Seasons           map[string]SeasonLink      `json:"seasons"`
	SeasonsCount      jsonx.Number               `json:"seasons_count"`
	Iframe            *string                    `json:"iframe"`
	IframeTrailer     *string                    `json:"iframe_trailer"`
	TranslationIframe map[string]TranslationLink `json:"translation_iframe"`
}

type Page struct {
	Items    []RawItem
	NextPage int
}

type DetailParams struct {
	TokenMovie *string
	KPID       *float64
	TMDBID     *float64
	IMDBID     *string
}

type detailResponse struct {
	Status    *string  `json:"status"`
	Data      *RawItem `json:"data"`
	ErrorInfo *string  `json:"error_info"`
}

func (c *Client) Detail(ctx context.Context, params DetailParams) (*RawItem, error) {
	selectors := detailSelectors(params)
	if len(selectors) == 0 {
		return nil, nil
	}
	if c.Token == "" {
		return nil, errors.New("ALLOHA_TOKEN is not configured")
	}

	var firstErr error
	for _, selector := range selectors {
		item, err := c.detail(ctx, selector)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if item != nil {
			return item, nil
		}
	}
	return nil, firstErr
}

func (c *Client) detail(ctx context.Context, selector string) (*RawItem, error) {
	if err := c.sem.Acquire(ctx, 1); err != nil {
		return nil, err
	}
	defer c.sem.Release(1)

	endpoint := c.Base + "?token=" + url.QueryEscape(c.Token) + "&" + selector

	var payload detailResponse
	if err := c.http.FetchJSON(ctx, httpx.Request{URL: endpoint, Timeout: requestTimeout}, &payload); err != nil {
		return nil, err
	}
	if payload.Status == nil || *payload.Status != "success" || payload.Data == nil {
		return nil, nil
	}
	return payload.Data, nil
}

func detailSelectors(params DetailParams) []string {
	selectors := []string{}
	if params.TokenMovie != nil && *params.TokenMovie != "" {
		selectors = append(selectors, "token_movie="+url.QueryEscape(*params.TokenMovie))
	}
	if params.KPID != nil && *params.KPID > 0 {
		selectors = append(selectors, "kp="+jsonx.Format(*params.KPID))
	}
	if params.IMDBID != nil && *params.IMDBID != "" {
		selectors = append(selectors, "imdb="+url.QueryEscape(*params.IMDBID))
	}
	if params.TMDBID != nil && *params.TMDBID > 0 {
		selectors = append(selectors, "tmdb="+jsonx.Format(*params.TMDBID))
	}
	return selectors
}

type Client struct {
	http  *httpx.Client
	sem   *semaphore.Weighted
	Token string
	Base  string
}

func New(token, baseURL string) *Client {
	base := baseURL
	if base == "" {
		base = DefaultBaseURL
	}
	if !strings.HasSuffix(base, "/") {
		base += "/"
	}
	return &Client{http: httpx.New(), sem: semaphore.NewWeighted(2), Token: token, Base: base}
}

type listResponse struct {
	Status    *string      `json:"status"`
	Data      []RawItem    `json:"data"`
	NextPage  jsonx.Number `json:"next_page"`
	ErrorInfo *string      `json:"error_info"`
}

func (c *Client) List(ctx context.Context, page int) (*Page, error) {
	if c.Token == "" {
		return nil, errors.New("ALLOHA_TOKEN is not configured")
	}
	if page < 1 {
		page = 1
	}

	if err := c.sem.Acquire(ctx, 1); err != nil {
		return nil, err
	}
	defer c.sem.Release(1)

	endpoint := c.Base + "?token=" + url.QueryEscape(c.Token) + "&list&page=" + strconv.Itoa(page)

	var payload listResponse
	err := c.http.FetchJSON(ctx, httpx.Request{URL: endpoint, Timeout: requestTimeout}, &payload)
	if err != nil {
		return nil, err
	}
	if payload.Status == nil || *payload.Status != "success" {
		return nil, errors.New("Alloha list failed: " + failureReason(payload))
	}

	next, _ := payload.NextPage.Positive()
	return &Page{Items: payload.Data, NextPage: int(next)}, nil
}

func failureReason(payload listResponse) string {
	if payload.ErrorInfo != nil {
		return *payload.ErrorInfo
	}
	if payload.Status != nil {
		return *payload.Status
	}
	return "unknown error"
}
