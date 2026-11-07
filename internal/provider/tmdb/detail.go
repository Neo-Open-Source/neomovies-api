package tmdb

import (
	"context"
	"net/url"
	"strconv"
)

type Genre struct {
	ID   float64 `json:"id"`
	Name string  `json:"name"`
}

type Company struct {
	ID   float64 `json:"id"`
	Name string  `json:"name"`
}

type Season struct {
	SeasonNumber float64 `json:"season_number"`
	EpisodeCount float64 `json:"episode_count"`
	Name         string  `json:"name"`
	AirDate      string  `json:"air_date"`
	PosterPath   string  `json:"poster_path"`
}

type Detail struct {
	ID                  float64   `json:"id"`
	Title               string    `json:"title"`
	Name                string    `json:"name"`
	OriginalTitle       string    `json:"original_title"`
	OriginalName        string    `json:"original_name"`
	Overview            string    `json:"overview"`
	PosterPath          string    `json:"poster_path"`
	BackdropPath        string    `json:"backdrop_path"`
	ReleaseDate         string    `json:"release_date"`
	FirstAirDate        string    `json:"first_air_date"`
	Runtime             float64   `json:"runtime"`
	EpisodeRunTime      []float64 `json:"episode_run_time"`
	NumberOfSeasons     float64   `json:"number_of_seasons"`
	NumberOfEpisodes    float64   `json:"number_of_episodes"`
	Status              string    `json:"status"`
	Tagline             string    `json:"tagline"`
	VoteAverage         float64   `json:"vote_average"`
	VoteCount           float64   `json:"vote_count"`
	Popularity          float64   `json:"popularity"`
	Genres              []Genre   `json:"genres"`
	IMDBID              string    `json:"imdb_id"`
	Seasons             []Season  `json:"seasons"`
	ProductionCompanies []Company `json:"production_companies"`
	Networks            []Company `json:"networks"`
}

type CastMember struct {
	ID          float64 `json:"id"`
	Name        string  `json:"name"`
	Character   string  `json:"character"`
	ProfilePath string  `json:"profile_path"`
	Order       float64 `json:"order"`
}

type CrewMember struct {
	ID          float64 `json:"id"`
	Name        string  `json:"name"`
	Job         string  `json:"job"`
	Department  string  `json:"department"`
	ProfilePath string  `json:"profile_path"`
}

type Credits struct {
	Cast []CastMember `json:"cast"`
	Crew []CrewMember `json:"crew"`
}

func (c *Client) Detail(ctx context.Context, media string, id float64) (*Detail, error) {
	endpoint := "/" + media + "/" + strconv.FormatFloat(id, 'f', 0, 64)
	values := url.Values{}
	values.Set("language", language)

	var payload Detail
	if err := c.get(ctx, endpoint, values, &payload); err != nil {
		return nil, err
	}
	return &payload, nil
}

func (c *Client) Credits(ctx context.Context, media string, id float64) (*Credits, error) {
	endpoint := "/" + media + "/" + strconv.FormatFloat(id, 'f', 0, 64) + "/credits"
	values := url.Values{}
	values.Set("language", language)

	var payload Credits
	if err := c.get(ctx, endpoint, values, &payload); err != nil {
		return nil, err
	}
	return &payload, nil
}
