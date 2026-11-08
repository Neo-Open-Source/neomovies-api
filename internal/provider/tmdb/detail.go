package tmdb

import (
	"context"
	"net/url"
	"sort"
	"strconv"
	"strings"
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

func (c *Client) Certification(ctx context.Context, media string, id float64) (*string, error) {
	base := "/" + media + "/" + strconv.FormatFloat(id, 'f', 0, 64)
	if media == "movie" {
		var payload struct {
			Results []struct {
				Country string `json:"iso_3166_1"`
				Dates   []struct {
					Certification string `json:"certification"`
				} `json:"release_dates"`
			} `json:"results"`
		}
		if err := c.get(ctx, base+"/release_dates", url.Values{}, &payload); err != nil {
			return nil, err
		}
		byCountry := map[string]string{}
		for _, result := range payload.Results {
			for _, date := range result.Dates {
				if strings.TrimSpace(date.Certification) != "" {
					byCountry[result.Country] = strings.TrimSpace(date.Certification)
					break
				}
			}
		}
		return pickCertification(byCountry), nil
	}

	var payload struct {
		Results []struct {
			Country string `json:"iso_3166_1"`
			Rating  string `json:"rating"`
		} `json:"results"`
	}
	if err := c.get(ctx, base+"/content_ratings", url.Values{}, &payload); err != nil {
		return nil, err
	}
	byCountry := map[string]string{}
	for _, result := range payload.Results {
		if strings.TrimSpace(result.Rating) != "" {
			byCountry[result.Country] = strings.TrimSpace(result.Rating)
		}
	}
	return pickCertification(byCountry), nil
}

func pickCertification(byCountry map[string]string) *string {
	for _, country := range []string{"RU", "US"} {
		if value := byCountry[country]; value != "" {
			return &value
		}
	}
	for _, value := range byCountry {
		if value != "" {
			return &value
		}
	}
	return nil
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

type imageEntry struct {
	FilePath    string  `json:"file_path"`
	Language    string  `json:"iso_639_1"`
	VoteAverage float64 `json:"vote_average"`
	VoteCount   float64 `json:"vote_count"`
}

// Logos returns language-preferred logo paths (ru → en → textless), capped at 3.
func (c *Client) Logos(ctx context.Context, media string, id float64) ([]string, error) {
	endpoint := "/" + media + "/" + strconv.FormatFloat(id, 'f', 0, 64) + "/images"
	values := url.Values{}
	values.Set("include_image_language", "ru,en,null")

	var payload struct {
		Logos []imageEntry `json:"logos"`
	}
	if err := c.get(ctx, endpoint, values, &payload); err != nil {
		return nil, err
	}

	sort.SliceStable(payload.Logos, func(i, j int) bool {
		left, right := languageRank(payload.Logos[i].Language), languageRank(payload.Logos[j].Language)
		if left != right {
			return left < right
		}
		return payload.Logos[i].VoteCount > payload.Logos[j].VoteCount
	})

	paths := make([]string, 0, 3)
	for _, logo := range payload.Logos {
		if logo.FilePath == "" {
			continue
		}
		paths = append(paths, logo.FilePath)
		if len(paths) == 3 {
			break
		}
	}
	return paths, nil
}

func languageRank(value string) int {
	switch value {
	case "ru":
		return 0
	case "en":
		return 1
	default:
		return 2
	}
}
