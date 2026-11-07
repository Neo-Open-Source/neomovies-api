package media

import (
	"context"
	"sort"

	"openruntimes/handler/internal/platform/jsonx"
	"openruntimes/handler/internal/provider/tmdb"
)

const personProfileSize = "w342"

type Person struct {
	TMDBID     float64  `json:"tmdbId"`
	Name       string   `json:"name"`
	Profile    *string  `json:"profile"`
	Profiles   []string `json:"profiles"`
	Department string   `json:"department"`
}

type PersonCredit struct {
	TMDBID        float64 `json:"tmdbId"`
	MediaType     string  `json:"mediaType"`
	Title         string  `json:"title"`
	OriginalTitle *string `json:"originalTitle"`
	Overview      *string `json:"overview"`
	Poster        *string `json:"poster"`
	ReleaseDate   *string `json:"releaseDate"`
	VoteAverage   float64 `json:"voteAverage"`
	VoteCount     float64 `json:"voteCount"`
	Popularity    float64 `json:"popularity"`
	Role          *string `json:"role"`
	CreditType    string  `json:"creditType"`
}

type PersonFilmography struct {
	Items        []PersonCredit `json:"items"`
	Page         int            `json:"page"`
	TotalPages   int            `json:"totalPages"`
	TotalResults int            `json:"totalResults"`
}

func (s *Service) Person(ctx context.Context, id float64) (Person, error) {
	person, err := s.tmdb.Person(ctx, id)
	if err != nil {
		return Person{}, err
	}

	profiles := []string{}
	if person.ProfilePath != "" {
		for _, size := range []string{"w185", personProfileSize, "w500"} {
			if url := imageURL(person.ProfilePath, size); url != nil {
				profiles = append(profiles, *url)
			}
		}
	}

	return Person{
		TMDBID:     person.ID,
		Name:       person.Name,
		Profile:    imageURL(person.ProfilePath, personProfileSize),
		Profiles:   profiles,
		Department: person.KnownForDepartment,
	}, nil
}

func (s *Service) PersonCredits(ctx context.Context, id float64, page, limit int) (PersonFilmography, error) {
	person, err := s.tmdb.Person(ctx, id)
	if err != nil {
		return PersonFilmography{}, err
	}
	if page < 1 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}
	limit = min(limit, 50)

	items := []PersonCredit{}
	seen := map[string]int{}
	appendCredits := func(credits []tmdb.PersonCredit) {
		for _, credit := range credits {
			if credit.MediaType != "movie" && credit.MediaType != "tv" {
				continue
			}
			key := credit.MediaType + ":" + jsonx.Format(credit.ID)
			item := personCredit(credit)
			if index, ok := seen[key]; ok {
				if items[index].CreditType == "crew" && item.CreditType == "cast" {
					items[index] = item
				}
				continue
			}
			seen[key] = len(items)
			items = append(items, item)
		}
	}
	appendCredits(person.CombinedCredits.Cast)
	appendCredits(person.CombinedCredits.Crew)

	sort.SliceStable(items, func(a, b int) bool {
		if items[a].Popularity != items[b].Popularity {
			return items[a].Popularity > items[b].Popularity
		}
		return items[a].Title < items[b].Title
	})

	total := len(items)
	totalPages := 0
	if total > 0 {
		totalPages = (total + limit - 1) / limit
	}
	start := min((page-1)*limit, total)
	end := min(start+limit, total)

	return PersonFilmography{
		Items:        items[start:end],
		Page:         page,
		TotalPages:   totalPages,
		TotalResults: total,
	}, nil
}

func personCredit(credit tmdb.PersonCredit) PersonCredit {
	title := credit.Title
	original := credit.OriginalTitle
	date := credit.ReleaseDate
	if credit.MediaType == "tv" {
		title = credit.Name
		original = credit.OriginalName
		date = credit.FirstAirDate
	}

	role := credit.Character
	creditType := "cast"
	if role == "" {
		role = credit.Job
		creditType = "crew"
	}

	return PersonCredit{
		TMDBID:        credit.ID,
		MediaType:     credit.MediaType,
		Title:         title,
		OriginalTitle: text(original),
		Overview:      text(credit.Overview),
		Poster:        imageURL(credit.PosterPath, posterSize),
		ReleaseDate:   text(date),
		VoteAverage:   credit.VoteAverage,
		VoteCount:     credit.VoteCount,
		Popularity:    credit.Popularity,
		Role:          text(role),
		CreditType:    creditType,
	}
}
