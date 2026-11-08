package media

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"openruntimes/handler/internal/cache"

	"openruntimes/handler/internal/catalog"
	"openruntimes/handler/internal/platform/jsonx"
	"openruntimes/handler/internal/provider/kinopoisk"
	"openruntimes/handler/internal/provider/shikimori"
	"openruntimes/handler/internal/provider/tmdb"
	"openruntimes/handler/internal/store"
)

const (
	posterSize   = "w500"
	backdropSize = "w1280"
	profileSize  = "w185"
	stillSize    = "w300"
	logoSize     = "w500"

	availabilityConcurrency = 4
	relatedMinVotes         = 5
)

func localizedTitle(title string) bool {
	for _, char := range title {
		if (char >= 'A' && char <= 'Z') || (char >= 'a' && char <= 'z') || (char >= 'А' && char <= 'я') || char == 'Ё' || char == 'ё' {
			return true
		}
	}
	return false
}

type Service struct {
	tmdb        *tmdb.Client
	kinopoisk   *kinopoisk.Client
	shikimori   *shikimori.Client
	catalog     *catalog.Service
	collections *cache.Memory[[]Collection]
	details     *cache.Memory[Item]
	credits     *cache.Memory[Credits]
	characters  *cache.Memory[[]Character]
}

func New(tmdbClient *tmdb.Client, kinopoiskClient *kinopoisk.Client, shikimoriClient *shikimori.Client, catalogService *catalog.Service) *Service {
	return &Service{
		tmdb:        tmdbClient,
		kinopoisk:   kinopoiskClient,
		shikimori:   shikimoriClient,
		catalog:     catalogService,
		collections: cache.NewMemory[[]Collection](10*time.Minute, 1),
		details:     cache.NewMemory[Item](time.Minute, 500),
		credits:     cache.NewMemory[Credits](10*time.Minute, 500),
		characters:  cache.NewMemory[[]Character](30*time.Minute, 500),
	}
}

type Genre struct {
	ID   float64 `json:"id"`
	Name string  `json:"name"`
}

type Season struct {
	SeasonNumber float64 `json:"seasonNumber"`
	EpisodeCount float64 `json:"episodeCount"`
	Name         string  `json:"name"`
	AirDate      *string `json:"airDate"`
	Poster       *string `json:"poster"`
}

type Item struct {
	MediaType        string   `json:"mediaType"`
	TMDBID           float64  `json:"tmdbId"`
	Title            string   `json:"title"`
	OriginalTitle    *string  `json:"originalTitle"`
	Overview         *string  `json:"overview"`
	Poster           *string  `json:"poster"`
	Backdrop         *string  `json:"backdrop"`
	ReleaseDate      *string  `json:"releaseDate"`
	Genres           []Genre  `json:"genres"`
	VoteAverage      float64  `json:"voteAverage"`
	VoteCount        float64  `json:"voteCount"`
	Popularity       float64  `json:"popularity"`
	Runtime          *float64 `json:"runtime"`
	NumberOfSeasons  *float64 `json:"numberOfSeasons"`
	NumberOfEpisodes *float64 `json:"numberOfEpisodes"`
	Status           *string  `json:"status"`
	Tagline          *string  `json:"tagline"`
	Seasons          []Season `json:"seasons,omitempty"`

	IMDBID         *string  `json:"imdbId"`
	KPID           *float64 `json:"kpId"`
	ShikimoriID    *float64 `json:"shikimoriId,omitempty"`
	Available      bool     `json:"available"`
	Providers      []string `json:"providers"`
	CatalogKey     *string  `json:"catalogKey"`
	AgeRating      *string  `json:"ageRating"`
	Logo           *string  `json:"logo"`
	Logos          []string `json:"logos"`
	ProviderRating *float64 `json:"providerRating"`
	ProviderVotes  *float64 `json:"providerVotes"`
}

type CastMember struct {
	ID        float64 `json:"id"`
	Name      string  `json:"name"`
	Character string  `json:"character"`
	Profile   *string `json:"profile"`
	Order     float64 `json:"order"`
}

type CrewMember struct {
	ID         float64 `json:"id"`
	Name       string  `json:"name"`
	Job        string  `json:"job"`
	Department string  `json:"department"`
	Profile    *string `json:"profile"`
}

type Credits struct {
	Cast []CastMember `json:"cast"`
	Crew []CrewMember `json:"crew"`
}

func (s *Service) Detail(ctx context.Context, mediaType string, id float64) (Item, error) {
	if mediaType != "movie" && mediaType != "tv" {
		return Item{}, errors.New("type must be movie or tv")
	}
	cacheKey := mediaType + ":" + strconv.FormatFloat(id, 'f', 0, 64)
	if cached, ok := s.details.Get(cacheKey); ok {
		return cached, nil
	}

	detail, err := s.tmdb.Detail(ctx, mediaType, id)
	if err != nil {
		return Item{}, err
	}

	item := s.baseItem(mediaType, detail)
	s.attachAvailability(ctx, mediaType, detail, &item)
	if certification, err := s.tmdb.Certification(ctx, mediaType, detail.ID); err == nil && certification != nil {
		item.AgeRating = catalog.NormalizeAgeRating(*certification)
	}
	if logos, err := s.tmdb.Logos(ctx, mediaType, detail.ID); err == nil {
		for _, logo := range logos {
			if url := imageURL(logo, logoSize); url != nil {
				item.Logos = append(item.Logos, *url)
			}
		}
		if len(item.Logos) > 0 {
			item.Logo = &item.Logos[0]
		}
	}
	s.details.Set(cacheKey, item)
	return item, nil
}

func (s *Service) Credits(ctx context.Context, mediaType string, id float64) (Credits, error) {
	if mediaType != "movie" && mediaType != "tv" {
		return Credits{}, errors.New("type must be movie or tv")
	}
	cacheKey := mediaType + ":" + strconv.FormatFloat(id, 'f', 0, 64)
	if cached, ok := s.credits.Get(cacheKey); ok {
		return cached, nil
	}

	credits, err := s.tmdb.Credits(ctx, mediaType, id)
	if err != nil {
		return Credits{}, err
	}

	result := Credits{Cast: []CastMember{}, Crew: []CrewMember{}}
	for _, member := range credits.Cast {
		result.Cast = append(result.Cast, CastMember{
			ID:        member.ID,
			Name:      member.Name,
			Character: member.Character,
			Profile:   imageURL(member.ProfilePath, profileSize),
			Order:     member.Order,
		})
	}
	for _, member := range credits.Crew {
		result.Crew = append(result.Crew, CrewMember{
			ID:         member.ID,
			Name:       member.Name,
			Job:        member.Job,
			Department: member.Department,
			Profile:    imageURL(member.ProfilePath, profileSize),
		})
	}
	s.credits.Set(cacheKey, result)
	return result, nil
}

func (s *Service) baseItem(mediaType string, detail *tmdb.Detail) Item {
	title := detail.Title
	original := detail.OriginalTitle
	date := detail.ReleaseDate
	if mediaType == "tv" {
		title = detail.Name
		original = detail.OriginalName
		date = detail.FirstAirDate
	}

	genres := make([]Genre, 0, len(detail.Genres))
	for _, genre := range detail.Genres {
		genres = append(genres, Genre{ID: genre.ID, Name: genre.Name})
	}

	item := Item{
		MediaType:     mediaType,
		TMDBID:        detail.ID,
		Title:         title,
		OriginalTitle: text(original),
		Overview:      text(detail.Overview),
		Poster:        imageURL(detail.PosterPath, posterSize),
		Backdrop:      imageURL(detail.BackdropPath, backdropSize),
		ReleaseDate:   text(date),
		Genres:        genres,
		VoteAverage:   detail.VoteAverage,
		VoteCount:     detail.VoteCount,
		Popularity:    detail.Popularity,
		Status:        text(detail.Status),
		Tagline:       text(detail.Tagline),
		IMDBID:        text(detail.IMDBID),
		Providers:     []string{},
	}

	if mediaType == "tv" {
		if detail.NumberOfSeasons > 0 {
			item.NumberOfSeasons = jsonx.Ptr(detail.NumberOfSeasons)
		}
		if detail.NumberOfEpisodes > 0 {
			item.NumberOfEpisodes = jsonx.Ptr(detail.NumberOfEpisodes)
		}
		item.Seasons = make([]Season, 0, len(detail.Seasons))
		for _, season := range detail.Seasons {
			item.Seasons = append(item.Seasons, Season{
				SeasonNumber: season.SeasonNumber,
				EpisodeCount: season.EpisodeCount,
				Name:         season.Name,
				AirDate:      text(season.AirDate),
				Poster:       imageURL(season.PosterPath, posterSize),
			})
		}
	} else {
		runtime := detail.Runtime
		if len(detail.EpisodeRunTime) > 0 {
			runtime = detail.EpisodeRunTime[0]
		}
		if runtime > 0 {
			item.Runtime = jsonx.Ptr(runtime)
		}
	}

	return item
}

func (s *Service) attachAvailability(ctx context.Context, mediaType string, detail *tmdb.Detail, item *Item) {
	kind := catalog.KindMovie
	if mediaType == "tv" {
		kind = catalog.KindTV
	}

	title := item.Title
	availability, err := s.catalog.CheckAvailability(
		ctx,
		kind,
		nil,
		jsonx.Ptr(detail.ID),
		nil,
		item.IMDBID,
		title,
		yearOf(item.ReleaseDate),
	)
	if err != nil {
		return
	}

	item.Available = availability.Available
	item.Providers = availability.Providers
	item.KPID = availability.KPID
	if availability.IMDBID != nil {
		item.IMDBID = availability.IMDBID
	}
	if availability.Key != "" {
		item.CatalogKey = jsonx.Ptr(availability.Key)
	}
}

func yearOf(date *string) *int {
	if date == nil || len(*date) < 4 {
		return nil
	}
	year, err := strconv.Atoi((*date)[:4])
	if err != nil {
		return nil
	}
	return &year
}

func imageURL(path, size string) *string {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	url := tmdb.ImageBaseURL[:strings.LastIndex(tmdb.ImageBaseURL, "/")+1] + size + path
	return &url
}

func text(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

type ListItem struct {
	MediaType     string   `json:"mediaType"`
	TMDBID        float64  `json:"tmdbId"`
	Title         string   `json:"title"`
	OriginalTitle *string  `json:"originalTitle"`
	Overview      *string  `json:"overview"`
	Poster        *string  `json:"poster"`
	Backdrop      *string  `json:"backdrop"`
	ReleaseDate   *string  `json:"releaseDate"`
	VoteAverage   float64  `json:"voteAverage"`
	VoteCount     float64  `json:"voteCount"`
	Popularity    float64  `json:"popularity"`
	Available     *bool    `json:"available"`
	CatalogKey    *string  `json:"catalogKey"`
	Providers     []string `json:"providers,omitempty"`
}

type List struct {
	Items        []ListItem `json:"items"`
	Page         int        `json:"page"`
	TotalPages   int        `json:"totalPages"`
	TotalResults int        `json:"totalResults"`
	Label        *string    `json:"label,omitempty"`
}

type EpisodeInfo struct {
	EpisodeNumber int      `json:"episodeNumber"`
	Name          string   `json:"name"`
	Overview      *string  `json:"overview"`
	AirDate       *string  `json:"airDate"`
	Still         *string  `json:"still"`
	VoteAverage   float64  `json:"voteAverage"`
	VoteCount     float64  `json:"voteCount"`
	Runtime       *float64 `json:"runtime"`
}

type SeasonInfo struct {
	SeasonNumber int           `json:"seasonNumber"`
	Name         string        `json:"name"`
	Overview     *string       `json:"overview"`
	AirDate      *string       `json:"airDate"`
	Poster       *string       `json:"poster"`
	Episodes     []EpisodeInfo `json:"episodes"`
}

func (s *Service) Recommendations(ctx context.Context, mediaType string, id float64, page int, resolve bool) (List, error) {
	return s.related(ctx, mediaType, id, page, resolve, s.tmdb.Recommendations)
}

func (s *Service) Similar(ctx context.Context, mediaType string, id float64, page int, resolve bool) (List, error) {
	return s.related(ctx, mediaType, id, page, resolve, s.tmdb.Similar)
}

func (s *Service) related(
	ctx context.Context,
	mediaType string,
	id float64,
	page int,
	resolve bool,
	fetch func(context.Context, string, float64, int) (tmdb.Page, error),
) (List, error) {
	if mediaType != "movie" && mediaType != "tv" {
		return List{}, errors.New("type must be movie or tv")
	}

	payload, err := fetch(ctx, mediaType, id, page)
	if err != nil {
		return List{}, err
	}

	list, err := s.listFromPage(ctx, mediaType, payload)
	if err != nil || !resolve {
		return list, err
	}
	s.resolveUnknown(ctx, mediaType, list.Items)
	return list, nil
}

func (s *Service) resolveUnknown(ctx context.Context, mediaType string, items []ListItem) {
	kind := catalog.KindMovie
	if mediaType == "tv" {
		kind = catalog.KindTV
	}

	var mu sync.Mutex
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(availabilityConcurrency)

	for index := range items {
		if items[index].Available != nil {
			continue
		}

		group.Go(func() error {
			availability, err := s.catalog.CheckAvailability(
				groupCtx,
				kind,
				nil,
				&items[index].TMDBID,
				nil,
				nil,
				items[index].Title,
				yearOf(items[index].ReleaseDate),
			)
			if err != nil {
				return nil
			}

			available := availability.Available
			mu.Lock()
			items[index].Available = &available
			if availability.Key != "" {
				items[index].CatalogKey = &availability.Key
			}
			items[index].Providers = availability.Providers
			mu.Unlock()
			return nil
		})
	}
	_ = group.Wait()

	sort.SliceStable(items, func(i, j int) bool {
		return availabilityRank(items[i].Available) < availabilityRank(items[j].Available)
	})
}

func (s *Service) listFromPage(ctx context.Context, mediaType string, payload tmdb.Page) (List, error) {
	ids := make([]float64, 0, len(payload.Results))
	for _, result := range payload.Results {
		if result.ID > 0 {
			ids = append(ids, result.ID)
		}
	}

	known := map[float64]store.SearchHit{}
	if s.catalog != nil {
		found, err := s.catalog.AvailabilityByTMDB(ctx, ids)
		if err == nil {
			known = found
		}
	}

	items := make([]ListItem, 0, len(payload.Results))
	for _, result := range payload.Results {
		if result.ID <= 0 || result.TitleText() == "" {
			continue
		}
		// TMDB related/recommendations pages contain stub entries (no poster,
		// near-zero votes) and untranslated CJK titles; they read as junk.
		if result.PosterPath == "" || result.VoteCount < relatedMinVotes || !localizedTitle(result.TitleText()) {
			continue
		}

		item := ListItem{
			MediaType:     mediaType,
			TMDBID:        result.ID,
			Title:         result.TitleText(),
			OriginalTitle: text(result.OriginalTitleText()),
			Overview:      text(result.Overview),
			Poster:        imageURL(result.PosterPath, posterSize),
			Backdrop:      imageURL(result.BackdropPath, backdropSize),
			ReleaseDate:   text(result.Date()),
			VoteAverage:   result.VoteAverage,
			VoteCount:     result.VoteCount,
			Popularity:    result.Popularity,
		}

		if hit, ok := known[result.ID]; ok {
			available := hit.Available
			key := hit.Key
			item.Available = &available
			item.CatalogKey = &key
		}
		items = append(items, item)
	}

	sort.SliceStable(items, func(i, j int) bool {
		return availabilityRank(items[i].Available) < availabilityRank(items[j].Available)
	})

	return List{
		Items:        items,
		Page:         int(payload.Page),
		TotalPages:   int(payload.TotalPages),
		TotalResults: int(payload.TotalResults),
	}, nil
}

func (s *Service) Season(ctx context.Context, tvID float64, season int) (SeasonInfo, error) {
	detail, err := s.tmdb.Season(ctx, tvID, season)
	if err != nil {
		return SeasonInfo{}, err
	}

	info := SeasonInfo{
		SeasonNumber: int(detail.SeasonNumber),
		Name:         detail.Name,
		Overview:     text(detail.Overview),
		AirDate:      text(detail.AirDate),
		Poster:       imageURL(detail.PosterPath, posterSize),
		Episodes:     make([]EpisodeInfo, 0, len(detail.Episodes)),
	}
	for _, episode := range detail.Episodes {
		info.Episodes = append(info.Episodes, s.episodeInfo(episode))
	}
	return info, nil
}

func (s *Service) Episode(ctx context.Context, tvID float64, season, episode int) (EpisodeInfo, error) {
	detail, err := s.tmdb.Episode(ctx, tvID, season, episode)
	if err != nil {
		return EpisodeInfo{}, err
	}
	return s.episodeInfo(*detail), nil
}

func (s *Service) episodeInfo(detail tmdb.EpisodeDetail) EpisodeInfo {
	info := EpisodeInfo{
		EpisodeNumber: int(detail.EpisodeNumber),
		Name:          detail.Name,
		Overview:      text(detail.Overview),
		AirDate:       text(detail.AirDate),
		Still:         imageURL(detail.StillPath, stillSize),
		VoteAverage:   detail.VoteAverage,
		VoteCount:     detail.VoteCount,
	}
	if detail.Runtime > 0 {
		info.Runtime = jsonx.Ptr(detail.Runtime)
	}
	return info
}

func availabilityRank(value *bool) int {
	if value == nil {
		return 1
	}
	if *value {
		return 0
	}
	return 2
}
