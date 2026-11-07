package tmdb

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

type Person struct {
	ID                 float64       `json:"id"`
	Name               string        `json:"name"`
	ProfilePath        string        `json:"profile_path"`
	KnownForDepartment string        `json:"known_for_department"`
	CombinedCredits    PersonCredits `json:"combined_credits"`
}

type PersonCredit struct {
	ID            float64 `json:"id"`
	MediaType     string  `json:"media_type"`
	Title         string  `json:"title"`
	Name          string  `json:"name"`
	OriginalTitle string  `json:"original_title"`
	OriginalName  string  `json:"original_name"`
	Overview      string  `json:"overview"`
	ReleaseDate   string  `json:"release_date"`
	FirstAirDate  string  `json:"first_air_date"`
	VoteAverage   float64 `json:"vote_average"`
	VoteCount     float64 `json:"vote_count"`
	Popularity    float64 `json:"popularity"`
	PosterPath    string  `json:"poster_path"`
	Character     string  `json:"character"`
	Job           string  `json:"job"`
}

type PersonCredits struct {
	Cast []PersonCredit `json:"cast"`
	Crew []PersonCredit `json:"crew"`
}

func (c *Client) Person(ctx context.Context, id float64) (*Person, error) {
	values := url.Values{}
	values.Set("language", language)
	values.Set("append_to_response", "combined_credits")

	var payload Person
	if err := c.get(ctx, "/person/"+strconv.FormatFloat(id, 'f', 0, 64), values, &payload); err != nil {
		return nil, err
	}
	return &payload, nil
}

func (c *Client) Genres(ctx context.Context, media string) ([]Genre, error) {
	values := url.Values{}
	values.Set("language", language)

	var payload struct {
		Genres []Genre `json:"genres"`
	}
	if err := c.get(ctx, "/genre/"+media+"/list", values, &payload); err != nil {
		return nil, err
	}
	return payload.Genres, nil
}

func (c *Client) CompanyID(ctx context.Context, name string) (*float64, error) {
	values := url.Values{}
	values.Set("query", name)
	values.Set("language", language)

	var payload struct {
		Results []struct {
			ID   float64 `json:"id"`
			Name string  `json:"name"`
		} `json:"results"`
	}
	if err := c.get(ctx, "/search/company", values, &payload); err != nil {
		return nil, err
	}

	wanted := strings.ToLower(strings.TrimSpace(name))
	for _, result := range payload.Results {
		if strings.ToLower(strings.TrimSpace(result.Name)) == wanted {
			id := result.ID
			return &id, nil
		}
	}
	if len(payload.Results) == 0 {
		return nil, nil
	}
	id := payload.Results[0].ID
	return &id, nil
}

func (c *Client) KeywordID(ctx context.Context, name string) (*float64, error) {
	values := url.Values{}
	values.Set("query", name)

	var payload struct {
		Results []struct {
			ID   float64 `json:"id"`
			Name string  `json:"name"`
		} `json:"results"`
	}
	if err := c.get(ctx, "/search/keyword", values, &payload); err != nil {
		return nil, err
	}

	wanted := strings.ToLower(strings.TrimSpace(name))
	for _, result := range payload.Results {
		if strings.ToLower(strings.TrimSpace(result.Name)) == wanted {
			id := result.ID
			return &id, nil
		}
	}
	if len(payload.Results) == 0 {
		return nil, nil
	}
	id := payload.Results[0].ID
	return &id, nil
}
