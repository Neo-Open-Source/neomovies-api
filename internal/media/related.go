package media

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/sync/errgroup"

	"openruntimes/handler/internal/platform/jsonx"
	"openruntimes/handler/internal/provider/tmdb"
)

const relatedPageSize = 20

func (s *Service) RelatedByStudio(ctx context.Context, mediaType string, id float64, page int, resolve bool) (List, error) {
	if mediaType != "movie" && mediaType != "tv" {
		return List{}, errors.New("type must be movie or tv")
	}

	detail, err := s.tmdb.Detail(ctx, mediaType, id)
	if err != nil {
		return List{}, err
	}

	params := map[string]string{"sort_by": "popularity.desc"}
	label := ""

	if mediaType == "movie" {
		ids := companyIDs(detail.ProductionCompanies, 2)
		if len(ids) == 0 {
			return emptyList(page), nil
		}
		params["with_companies"] = strings.Join(ids, "|")
		label = detail.ProductionCompanies[0].Name
	} else {
		switch {
		case len(detail.Networks) > 0:
			params["with_networks"] = strconv.FormatFloat(detail.Networks[0].ID, 'f', 0, 64)
			label = detail.Networks[0].Name
		case len(detail.ProductionCompanies) > 0:
			params["with_companies"] = strings.Join(companyIDs(detail.ProductionCompanies, 2), "|")
			label = detail.ProductionCompanies[0].Name
		default:
			return emptyList(page), nil
		}
	}

	found, err := s.tmdb.Discover(ctx, mediaType, params, page)
	if err != nil {
		return List{}, err
	}

	filtered := found
	filtered.Results = make([]tmdb.Result, 0, len(found.Results))
	for _, result := range found.Results {
		if result.ID != id {
			filtered.Results = append(filtered.Results, result)
		}
	}

	list, err := s.listFromPage(ctx, mediaType, filtered)
	if err != nil {
		return List{}, err
	}
	list.TotalResults = len(list.Items)
	if label != "" {
		list.Label = jsonx.Ptr(label)
	}
	if resolve {
		s.resolveUnknown(ctx, mediaType, list.Items)
	}
	return list, nil
}

type castCandidate struct {
	credit tmdb.PersonCredit
	hits   int
}

func (s *Service) RelatedByCast(ctx context.Context, mediaType string, id float64, page int, resolve bool) (List, error) {
	if mediaType != "movie" && mediaType != "tv" {
		return List{}, errors.New("type must be movie or tv")
	}

	var credits *tmdb.Credits
	group, groupCtx := errgroup.WithContext(ctx)
	group.Go(func() error {
		found, err := s.tmdb.Credits(groupCtx, mediaType, id)
		if err != nil {
			return err
		}
		credits = found
		return nil
	})
	if err := group.Wait(); err != nil {
		return List{}, err
	}

	people := map[float64]bool{}
	for _, member := range credits.Cast {
		if len(people) >= 5 {
			break
		}
		people[member.ID] = true
	}
	creators := map[string]bool{
		"Creator": true, "Executive Producer": true, "Writer": true, "Director": true,
		"Original Series Creator": true, "Developer": true, "Novel": true, "Screenplay": true, "Story": true,
	}
	crew := 0
	for _, member := range credits.Crew {
		if crew >= 8 {
			break
		}
		if creators[member.Job] && !people[member.ID] {
			people[member.ID] = true
			crew++
		}
	}
	if len(people) == 0 {
		return emptyList(page), nil
	}

	candidates := map[string]*castCandidate{}
	var mu sync.Mutex
	work, workCtx := errgroup.WithContext(ctx)
	work.SetLimit(4)
	for personID := range people {
		personID := personID
		work.Go(func() error {
			person, err := s.tmdb.Person(workCtx, personID)
			if err != nil {
				return nil
			}
			local := map[string]*castCandidate{}
			for _, credit := range person.CombinedCredits.Cast {
				if credit.MediaType != mediaType || credit.ID == id {
					continue
				}
				key := credit.MediaType + ":" + jsonx.Format(credit.ID)
				entry, ok := local[key]
				if !ok {
					entry = &castCandidate{credit: credit}
					local[key] = entry
				}
				entry.hits++
			}
			mu.Lock()
			defer mu.Unlock()
			for key, entry := range local {
				if existing, ok := candidates[key]; ok {
					existing.hits++
					continue
				}
				candidates[key] = entry
			}
			return nil
		})
	}
	_ = work.Wait()

	ranked := make([]*castCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		ranked = append(ranked, candidate)
	}
	sort.SliceStable(ranked, func(a, b int) bool {
		if ranked[a].hits != ranked[b].hits {
			return ranked[a].hits > ranked[b].hits
		}
		return ranked[a].credit.Popularity > ranked[b].credit.Popularity
	})

	start := min(max(page-1, 0)*relatedPageSize, len(ranked))
	end := min(start+relatedPageSize, len(ranked))
	items := make([]ListItem, 0, end-start)
	for _, candidate := range ranked[start:end] {
		items = append(items, listItemFromPersonCredit(mediaType, candidate.credit))
	}

	totalPages := 0
	if len(ranked) > 0 {
		totalPages = (len(ranked) + relatedPageSize - 1) / relatedPageSize
	}
	list := List{Items: items, Page: max(page, 1), TotalPages: totalPages, TotalResults: len(ranked)}
	if resolve {
		s.resolveUnknown(ctx, mediaType, list.Items)
	}
	return list, nil
}

func listItemFromPersonCredit(mediaType string, credit tmdb.PersonCredit) ListItem {
	title := credit.Title
	original := credit.OriginalTitle
	date := credit.ReleaseDate
	if mediaType == "tv" {
		title = credit.Name
		original = credit.OriginalName
		date = credit.FirstAirDate
	}

	return ListItem{
		MediaType:     mediaType,
		TMDBID:        credit.ID,
		Title:         title,
		OriginalTitle: text(original),
		Overview:      text(credit.Overview),
		Poster:        imageURL(credit.PosterPath, posterSize),
		Backdrop:      nil,
		ReleaseDate:   text(date),
		VoteAverage:   credit.VoteAverage,
		VoteCount:     credit.VoteCount,
		Popularity:    credit.Popularity,
	}
}

func companyIDs(companies []tmdb.Company, limit int) []string {
	ids := make([]string, 0, limit)
	for _, company := range companies {
		if company.ID <= 0 {
			continue
		}
		ids = append(ids, strconv.FormatFloat(company.ID, 'f', 0, 64))
		if len(ids) == limit {
			break
		}
	}
	return ids
}

func emptyList(page int) List {
	return List{Items: []ListItem{}, Page: max(page, 1)}
}
