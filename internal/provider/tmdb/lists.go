package tmdb

import (
	"context"
	"net/url"
	"strconv"
)

type Page struct {
	Results      []Result `json:"results"`
	Page         float64  `json:"page"`
	TotalPages   float64  `json:"total_pages"`
	TotalResults float64  `json:"total_results"`
}

type EpisodeDetail struct {
	AirDate       string  `json:"air_date"`
	EpisodeNumber float64 `json:"episode_number"`
	Name          string  `json:"name"`
	Overview      string  `json:"overview"`
	StillPath     string  `json:"still_path"`
	VoteAverage   float64 `json:"vote_average"`
	VoteCount     float64 `json:"vote_count"`
	Runtime       float64 `json:"runtime"`
}

type SeasonDetail struct {
	AirDate      string          `json:"air_date"`
	Name         string          `json:"name"`
	Overview     string          `json:"overview"`
	PosterPath   string          `json:"poster_path"`
	SeasonNumber float64         `json:"season_number"`
	Episodes     []EpisodeDetail `json:"episodes"`
}

func (c *Client) Recommendations(ctx context.Context, media string, id float64, page int) (Page, error) {
	return c.pageList(ctx, media, id, "recommendations", page)
}

func (c *Client) Similar(ctx context.Context, media string, id float64, page int) (Page, error) {
	return c.pageList(ctx, media, id, "similar", page)
}

func (c *Client) pageList(ctx context.Context, media string, id float64, relation string, page int) (Page, error) {
	if page < 1 {
		page = 1
	}

	values := url.Values{}
	values.Set("language", language)
	values.Set("page", strconv.Itoa(page))

	endpoint := "/" + media + "/" + strconv.FormatFloat(id, 'f', 0, 64) + "/" + relation
	var payload Page
	if err := c.get(ctx, endpoint, values, &payload); err != nil {
		return Page{}, err
	}
	return payload, nil
}

func (c *Client) Season(ctx context.Context, tvID float64, season int) (*SeasonDetail, error) {
	values := url.Values{}
	values.Set("language", language)

	endpoint := "/tv/" + strconv.FormatFloat(tvID, 'f', 0, 64) + "/season/" + strconv.Itoa(season)
	var payload SeasonDetail
	if err := c.get(ctx, endpoint, values, &payload); err != nil {
		return nil, err
	}
	return &payload, nil
}

func (c *Client) Episode(ctx context.Context, tvID float64, season, episode int) (*EpisodeDetail, error) {
	values := url.Values{}
	values.Set("language", language)

	endpoint := "/tv/" + strconv.FormatFloat(tvID, 'f', 0, 64) + "/season/" + strconv.Itoa(season) +
		"/episode/" + strconv.Itoa(episode)
	var payload EpisodeDetail
	if err := c.get(ctx, endpoint, values, &payload); err != nil {
		return nil, err
	}
	return &payload, nil
}

type NextEpisode struct {
	AirDate       string  `json:"air_date"`
	SeasonNumber  float64 `json:"season_number"`
	EpisodeNumber float64 `json:"episode_number"`
	Name          string  `json:"name"`
}

func (c *Client) DiscoverMoviesBetween(ctx context.Context, from, to string, page int) (Page, error) {
	values := url.Values{}
	values.Set("language", language)
	values.Set("page", strconv.Itoa(max(page, 1)))
	values.Set("sort_by", "popularity.desc")
	values.Set("primary_release_date.gte", from)
	values.Set("primary_release_date.lte", to)

	var payload Page
	if err := c.get(ctx, "/discover/movie", values, &payload); err != nil {
		return Page{}, err
	}
	return payload, nil
}

func (c *Client) DiscoverTVBetween(ctx context.Context, from, to string, page int) (Page, error) {
	values := url.Values{}
	values.Set("language", language)
	values.Set("page", strconv.Itoa(max(page, 1)))
	values.Set("sort_by", "popularity.desc")
	values.Set("air_date.gte", from)
	values.Set("air_date.lte", to)

	var payload Page
	if err := c.get(ctx, "/discover/tv", values, &payload); err != nil {
		return Page{}, err
	}
	return payload, nil
}

func (c *Client) NextEpisode(ctx context.Context, tvID float64) (*NextEpisode, error) {
	endpoint := "/tv/" + strconv.FormatFloat(tvID, 'f', 0, 64)
	values := url.Values{}
	values.Set("language", language)

	var payload struct {
		Next *NextEpisode `json:"next_episode_to_air"`
	}
	if err := c.get(ctx, endpoint, values, &payload); err != nil {
		return nil, err
	}
	return payload.Next, nil
}

func (c *Client) Discover(ctx context.Context, media string, params map[string]string, page int) (Page, error) {
	if page < 1 {
		page = 1
	}

	values := url.Values{}
	values.Set("language", language)
	values.Set("page", strconv.Itoa(page))
	values.Set("sort_by", "popularity.desc")
	for key, value := range params {
		values.Set(key, value)
	}

	endpoint := "/discover/" + media
	var payload Page
	if err := c.get(ctx, endpoint, values, &payload); err != nil {
		return Page{}, err
	}
	return payload, nil
}
