package media

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"

	"openruntimes/handler/internal/catalog"
	"openruntimes/handler/internal/platform/jsonx"
)

type Character struct {
	ID          float64  `json:"id"`
	Name        string   `json:"name"`
	NameRussian *string  `json:"nameRussian"`
	Image       *string  `json:"image"`
	Role        string   `json:"role"`
	Seiyuu      []string `json:"seiyuu"`
}

const (
	characterLimit = 40
	shikimoriBase  = "https://shikimori.io"
)

func (s *Service) CharactersByKey(ctx context.Context, key string) ([]Character, error) {
	if cached, ok := s.characters.Get(key); ok {
		return cached, nil
	}

	card, ok, err := s.catalog.CardByKey(ctx, key)
	if err != nil {
		return nil, err
	}
	if !ok || card.ShikimoriID == nil || s.shikimori == nil {
		return []Character{}, nil
	}

	roles, err := s.shikimori.Characters(ctx, *card.ShikimoriID)
	if err != nil {
		return nil, err
	}

	characters := make([]Character, 0, min(len(roles), characterLimit))
	for _, role := range roles {
		if role.Character.ID <= 0 {
			continue
		}
		character := Character{
			ID:    role.Character.ID,
			Name:  role.Character.Name,
			Role:  characterRole(role.Roles),
			Image: characterImage(role.Character.Image.Original),
		}
		if russian := strings.TrimSpace(role.Character.Russian); russian != "" {
			character.NameRussian = jsonx.Ptr(russian)
		}
		if role.Person != nil {
			name := role.Person.Russian
			if name == "" {
				name = role.Person.Name
			}
			if name != "" {
				character.Seiyuu = append(character.Seiyuu, name)
			}
		}
		characters = append(characters, character)
		if len(characters) == characterLimit {
			break
		}
	}

	sort.SliceStable(characters, func(i, j int) bool {
		return roleRank(characters[i].Role) < roleRank(characters[j].Role)
	})
	s.characters.Set(key, characters)
	return characters, nil
}

func characterRole(roles []string) string {
	for _, role := range roles {
		switch role {
		case "Main":
			return "Главный"
		case "Supporting":
			return "Второстепенный"
		}
	}
	return ""
}

func roleRank(role string) int {
	switch role {
	case "Главный":
		return 0
	case "Второстепенный":
		return 1
	default:
		return 2
	}
}

func characterImage(path string) *string {
	if path == "" {
		return nil
	}
	if strings.HasPrefix(path, "http") {
		return jsonx.Ptr(path)
	}
	return jsonx.Ptr(shikimoriBase + path)
}

func (s *Service) DetailByKey(ctx context.Context, key string) (Item, error) {
	if cached, ok := s.details.Get("key:" + key); ok {
		return cached, nil
	}

	card, ok, err := s.catalog.CardByKey(ctx, key)
	if err != nil {
		return Item{}, err
	}
	if ok {
		item := s.itemFromCard(ctx, card)
		s.details.Set("key:"+key, item)
		return item, nil
	}

	if idText, found := strings.CutPrefix(key, "tmdb_"); found {
		id, err := strconv.ParseFloat(idText, 64)
		if err == nil && id > 0 {
			if item, movieErr := s.Detail(ctx, "movie", id); movieErr == nil {
				return item, nil
			}
			if item, tvErr := s.Detail(ctx, "tv", id); tvErr == nil {
				return item, nil
			}
		}
	}
	return Item{}, errors.New("media not found")
}

func (s *Service) CreditsByKey(ctx context.Context, key string) (Credits, error) {
	if cached, ok := s.credits.Get("key:" + key); ok {
		return cached, nil
	}

	card, ok, err := s.catalog.CardByKey(ctx, key)
	if err != nil {
		return Credits{}, err
	}
	if ok && card.TMDBID != nil {
		mediaType := "movie"
		if card.Kind != catalog.KindMovie {
			mediaType = "tv"
		}
		result, err := s.Credits(ctx, mediaType, *card.TMDBID)
		if err == nil {
			s.credits.Set("key:"+key, result)
		}
		return result, err
	}
	return Credits{Cast: []CastMember{}, Crew: []CrewMember{}}, nil
}

func (s *Service) itemFromCard(ctx context.Context, card catalog.Card) Item {
	mediaType := "movie"
	if card.Kind != catalog.KindMovie {
		mediaType = "tv"
	}

	item := Item{MediaType: mediaType, Providers: []string{}, Seasons: []Season{}}
	if card.TMDBID != nil {
		if detail, err := s.Detail(ctx, mediaType, *card.TMDBID); err == nil {
			item = detail
		} else {
			item.TMDBID = *card.TMDBID
		}
	}

	item.Title = card.Title
	if card.TitleOriginal != nil {
		item.OriginalTitle = card.TitleOriginal
	}
	if item.Overview == nil {
		item.Overview = card.Description
	}
	if item.Poster == nil {
		item.Poster = catalog.CanonicalPoster(card.Poster)
	}
	if card.ReleaseDate != nil {
		item.ReleaseDate = card.ReleaseDate
	} else if item.ReleaseDate == nil && card.Year != nil {
		item.ReleaseDate = jsonx.Ptr(strconv.Itoa(*card.Year))
	}
	if len(item.Genres) == 0 {
		names := card.GenresRu
		if len(names) == 0 {
			names = card.Genres
		}
		for index, name := range names {
			item.Genres = append(item.Genres, Genre{ID: float64(index + 1), Name: name})
		}
	}
	if item.VoteAverage == 0 && card.Rating != nil {
		item.VoteAverage = *card.Rating
	}
	if item.VoteCount == 0 && card.Votes != nil {
		item.VoteCount = *card.Votes
	}
	if mediaType == "tv" {
		if item.NumberOfSeasons == nil {
			item.NumberOfSeasons = card.Seasons
		}
		if item.NumberOfEpisodes == nil {
			item.NumberOfEpisodes = card.Episodes
		}
	}
	if item.Status == nil && card.Status != nil {
		status := string(*card.Status)
		item.Status = &status
	}
	if item.AgeRating == nil {
		item.AgeRating = card.AgeRating
	}
	if item.KPID == nil {
		item.KPID = card.KPID
	}
	if item.IMDBID == nil {
		item.IMDBID = card.IMDBID
	}
	item.ShikimoriID = card.ShikimoriID
	item.ProviderRating = card.Rating
	item.ProviderVotes = card.Votes
	item.CatalogKey = jsonx.Ptr(card.Key)
	item.Available = item.Available || card.Available
	// Detail() checks availability by TMDB id only, which misses titles that
	// providers expose by Kinopoisk id. The index card knows the canonical ids.
	if card.Available && len(item.Providers) == 0 {
		kind := catalog.KindMovie
		if mediaType == "tv" {
			kind = catalog.KindTV
		}
		availability, err := s.catalog.CheckAvailability(
			ctx, kind, card.KPID, card.TMDBID, card.ShikimoriID, card.IMDBID, item.Title, yearOf(item.ReleaseDate),
		)
		if err == nil {
			if len(availability.Providers) > 0 {
				item.Providers = availability.Providers
			}
			if item.KPID == nil {
				item.KPID = availability.KPID
			}
		}
	}
	return item
}
