package catalog

import (
	"log/slog"

	"openruntimes/handler/internal/cache"
	"openruntimes/handler/internal/provider/alloha"
	"openruntimes/handler/internal/provider/anilist"
	"openruntimes/handler/internal/provider/kinopoisk"
	"openruntimes/handler/internal/provider/kodik"
	"openruntimes/handler/internal/provider/shikimori"
	"openruntimes/handler/internal/provider/tmdb"
	"openruntimes/handler/internal/store"
)

type Providers struct {
	Alloha    *alloha.Client
	Kodik     *kodik.Client
	TMDB      *tmdb.Client
	Kinopoisk *kinopoisk.Client
	AniList   *anilist.Client
	Shikimori *shikimori.Client
}

type Service struct {
	alloha    *alloha.Client
	kodik     *kodik.Client
	tmdb      *tmdb.Client
	kinopoisk *kinopoisk.Client
	anilist   *anilist.Client
	shikimori *shikimori.Client

	repo         store.Repository
	logger       *slog.Logger
	genres       *cache.Memory[[]tmdb.Genre]
	keywords     *cache.Memory[float64]
	discover     *cache.Memory[*SearchResult]
	studios      *cache.Memory[[]shikimori.Studio]
	companies    *cache.Memory[float64]
	browse       *cache.Memory[*BrowsePage]
	search       *cache.Memory[*SearchResult]
	index        *cache.Memory[*SearchResult]
	availability *cache.Memory[[]Payload]
}

func NewService(providers Providers, repo store.Repository, logger *slog.Logger) *Service {
	return &Service{
		alloha:       providers.Alloha,
		kodik:        providers.Kodik,
		tmdb:         providers.TMDB,
		kinopoisk:    providers.Kinopoisk,
		anilist:      providers.AniList,
		shikimori:    providers.Shikimori,
		repo:         repo,
		logger:       logger,
		genres:       cache.NewMemory[[]tmdb.Genre](genreCacheTTL, genreCacheLimit),
		keywords:     cache.NewMemory[float64](keywordCacheTTL, keywordCacheLimit),
		discover:     cache.NewMemory[*SearchResult](discoverCacheTTL, discoverCacheLimit),
		studios:      cache.NewMemory[[]shikimori.Studio](studioCacheTTL, studioCacheLimit),
		companies:    cache.NewMemory[float64](companyCacheTTL, companyCacheLimit),
		browse:       cache.NewMemory[*BrowsePage](browseCacheTTL, browseCacheLimit),
		search:       cache.NewMemory[*SearchResult](searchCacheTTL, searchCacheLimit),
		index:        cache.NewMemory[*SearchResult](searchCacheTTL, searchCacheLimit),
		availability: cache.NewMemory[[]Payload](availabilityCacheTTL, availabilityCacheLimit),
	}
}
