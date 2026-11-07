package media

import (
	"context"
	"errors"
	"sort"
	"sync"

	"golang.org/x/sync/errgroup"

	"openruntimes/handler/internal/catalog"
	"openruntimes/handler/internal/platform/jsonx"
	"openruntimes/handler/internal/provider/kinopoisk"
)

type collectionSpec struct {
	Slug           string
	Title          string
	Description    string
	Kind           string
	Category       string
	PrimaryCountry string
	Params         map[string]string
}

var collectionSpecs = []collectionSpec{
	{Slug: "top-250", Title: "Топ-250 Кинопоиска", Description: "Высшие оценки за всё время", Kind: "movie", Category: "TOP_250_MOVIES"},
	{Slug: "popular", Title: "Популярное сейчас", Description: "Что смотрят прямо сейчас", Kind: "movie", Category: "TOP_POPULAR_MOVIES"},
	{Slug: "comics", Title: "Комиксы", Description: "Супергерои и экранизации комиксов", Kind: "movie", Category: "COMICS_THEME"},
	{Slug: "family", Title: "Для всей семьи", Description: "Мультфильмы и семейное кино", Kind: "movie", Category: "FAMILY"},
	{Slug: "love", Title: "Про любовь", Description: "Романтика и мелодрамы", Kind: "movie", Category: "LOVE_THEME"},
	{Slug: "zombie", Title: "Зомби", Description: "Живые мертвецы и выжившие", Kind: "movie", Category: "ZOMBIE_THEME"},
	{Slug: "vampires", Title: "Вампиры", Description: "Клыки, ночь и кровь", Kind: "movie", Category: "VAMPIRE_THEME"},
	{Slug: "catastrophe", Title: "Катастрофы", Description: "Конец света на большом экране", Kind: "movie", Category: "CATASTROPHE_THEME"},
	{Slug: "closes-releases", Title: "Скоро в кино", Description: "Ближайшие премьеры", Kind: "movie", Category: "CLOSES_RELEASES"},
	{Slug: "top-tv", Title: "Топ сериалов", Description: "Лучшие сериалы по версии Кинопоиска", Kind: "tv", Category: "TOP_250_TV_SHOWS"},
	{Slug: "anime", Title: "Аниме: лучшие", Description: "Высокие оценки, полные истории", Kind: "anime",
		Params: map[string]string{"genres": "24", "type": "ALL", "order": "RATING"}},
	{Slug: "anime-popular", Title: "Аниме: популярные", Description: "Что смотрят больше всего", Kind: "anime",
		Params: map[string]string{"genres": "24", "type": "ALL", "order": "NUM_VOTE"}},
	{Slug: "dorama", Title: "Корейские дорамы", Description: "Лучшее из Кореи", Kind: "dorama",
		PrimaryCountry: "Корея Южная",
		Params:         map[string]string{"type": "TV_SERIES", "countries": "49", "order": "NUM_VOTE"}},
}

type Collection struct {
	Slug        string   `json:"slug"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Kind        string   `json:"kind"`
	Covers      []string `json:"covers"`
	Total       int      `json:"total"`
}

type CollectionItem struct {
	Key           string   `json:"key"`
	Kind          string   `json:"kind"`
	KPID          float64  `json:"kpId"`
	IMDBID        *string  `json:"imdbId"`
	Title         string   `json:"title"`
	TitleOriginal *string  `json:"titleOriginal"`
	Year          *float64 `json:"year"`
	Poster        *string  `json:"poster"`
	Rating        *float64 `json:"rating"`
	Genres        []string `json:"genres"`
	Available     *bool    `json:"available"`
	CatalogKey    *string  `json:"catalogKey"`
}

type CollectionPage struct {
	Collection   Collection       `json:"collection"`
	Items        []CollectionItem `json:"items"`
	Page         int              `json:"page"`
	TotalPages   int              `json:"totalPages"`
	TotalResults int              `json:"totalResults"`
}

var ErrCollectionNotFound = errors.New("collection not found")

func (s *Service) Collections(ctx context.Context) ([]Collection, error) {
	if cached, ok := s.collections.Get("list"); ok {
		return cached, nil
	}

	collections := make([]Collection, len(collectionSpecs))
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(4)

	for index, spec := range collectionSpecs {
		group.Go(func() error {
			films, total, err := s.collectionFilms(groupCtx, spec, 1)
			if err != nil {
				return nil
			}
			collections[index] = Collection{
				Slug:        spec.Slug,
				Title:       spec.Title,
				Description: spec.Description,
				Kind:        spec.Kind,
				Covers:      coversOf(films),
				Total:       int(total),
			}
			return nil
		})
	}
	_ = group.Wait()

	result := make([]Collection, 0, len(collections))
	for _, collection := range collections {
		if collection.Slug != "" {
			result = append(result, collection)
		}
	}

	s.collections.Set("list", result)
	return result, nil
}

func (s *Service) Collection(ctx context.Context, slug string, page int, resolve bool) (CollectionPage, error) {
	spec, ok := findSpec(slug)
	if !ok {
		return CollectionPage{}, ErrCollectionNotFound
	}

	films, total, err := s.collectionFilms(ctx, spec, page)
	if err != nil {
		return CollectionPage{}, err
	}

	items := s.collectionItems(ctx, spec, films, resolve)
	totalPages := 0
	if total > 0 {
		totalPages = (int(total) + 19) / 20
	}

	return CollectionPage{
		Collection: Collection{
			Slug:        spec.Slug,
			Title:       spec.Title,
			Description: spec.Description,
			Kind:        spec.Kind,
			Covers:      coversOf(films),
			Total:       int(total),
		},
		Items:        items,
		Page:         page,
		TotalPages:   totalPages,
		TotalResults: int(total),
	}, nil
}

func (s *Service) collectionFilms(ctx context.Context, spec collectionSpec, page int) ([]kinopoisk.Film, float64, error) {
	if spec.Category != "" {
		return s.kinopoisk.Collection(ctx, spec.Category, page)
	}
	return s.kinopoisk.FilmsByFilter(ctx, spec.Params, page)
}

func (s *Service) collectionItems(ctx context.Context, spec collectionSpec, films []kinopoisk.Film, resolve bool) []CollectionItem {
	films = primaryCountryFilms(spec, films)
	keys := make([]string, 0, len(films))
	for _, film := range films {
		keys = append(keys, catalog.KpKey(film.KinopoiskID))
	}

	known, err := s.catalog.AvailabilityByKeys(ctx, keys)
	if err != nil {
		known = nil
	}

	items := make([]CollectionItem, 0, len(films))
	for _, film := range films {
		key := catalog.KpKey(film.KinopoiskID)
		countries := catalog.CanonicalCountries(film.CountryNames())
		genres := catalog.CanonicalGenres(film.GenreNames())
		kind := catalog.KindFromKinopoisk(film.Type, countries, genres)

		item := CollectionItem{
			Key:           key,
			Kind:          string(kind),
			KPID:          film.KinopoiskID,
			IMDBID:        text(film.IMDBID),
			Title:         film.Title(),
			TitleOriginal: text(firstNonEmpty(film.NameEN, film.NameOriginal)),
			Year:          positiveValue(film.Year),
			Poster:        text(firstNonEmpty(film.PosterURL, film.PosterPreview)),
			Rating:        positiveValue(film.RatingKP),
			Genres:        genres,
		}

		if hit, ok := known[key]; ok {
			available := hit.Available
			catalogKey := hit.Key
			item.Available = &available
			item.CatalogKey = &catalogKey
		}
		items = append(items, item)
	}

	if resolve {
		s.resolveCollectionItems(ctx, items)
	}

	sort.SliceStable(items, func(i, j int) bool {
		return availabilityRank(items[i].Available) < availabilityRank(items[j].Available)
	})
	return items
}

func (s *Service) resolveCollectionItems(ctx context.Context, items []CollectionItem) {
	var mu sync.Mutex
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(availabilityConcurrency)

	for index := range items {
		if items[index].Available != nil {
			continue
		}

		group.Go(func() error {
			kind := catalog.Kind(items[index].Kind)
			kpID := items[index].KPID
			availability, err := s.catalog.CheckAvailability(
				groupCtx,
				kind,
				&kpID,
				nil,
				nil,
				items[index].IMDBID,
				items[index].Title,
				nil,
			)
			if err != nil {
				return nil
			}

			mu.Lock()
			available := availability.Available
			items[index].Available = &available
			if availability.Key != "" {
				items[index].CatalogKey = &availability.Key
			}
			mu.Unlock()
			return nil
		})
	}
	_ = group.Wait()
}

func primaryCountryFilms(spec collectionSpec, films []kinopoisk.Film) []kinopoisk.Film {
	if spec.PrimaryCountry == "" {
		return films
	}

	filtered := make([]kinopoisk.Film, 0, len(films))
	for _, film := range films {
		if len(film.Countries) > 0 && film.Countries[0].Country == spec.PrimaryCountry {
			filtered = append(filtered, film)
		}
	}
	return filtered
}

func findSpec(slug string) (collectionSpec, bool) {
	for _, spec := range collectionSpecs {
		if spec.Slug == slug {
			return spec, true
		}
	}
	return collectionSpec{}, false
}

func coversOf(films []kinopoisk.Film) []string {
	covers := []string{}
	for _, film := range films {
		poster := firstNonEmpty(film.PosterURL, film.PosterPreview)
		if poster != "" {
			covers = append(covers, poster)
			if len(covers) == 3 {
				break
			}
		}
	}
	return covers
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func positiveValue(value float64) *float64 {
	if value <= 0 {
		return nil
	}
	return jsonx.Ptr(value)
}
