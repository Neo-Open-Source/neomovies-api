package app

import (
	"openruntimes/handler/internal/catalog"
	"openruntimes/handler/internal/config"
	"openruntimes/handler/internal/provider/alloha"
	"openruntimes/handler/internal/provider/anilist"
	"openruntimes/handler/internal/provider/kinopoisk"
	"openruntimes/handler/internal/provider/kodik"
	"openruntimes/handler/internal/provider/shikimori"
	"openruntimes/handler/internal/provider/tmdb"
)

func Providers(cfg config.Config) catalog.Providers {
	return catalog.Providers{
		Alloha:    alloha.New(cfg.Alloha.Token, cfg.Alloha.BaseURL),
		Kodik:     kodik.New(cfg.Kodik.Token, cfg.Kodik.BaseURL),
		TMDB:      tmdb.New(cfg.TMDB.APIKey, cfg.TMDB.Token, cfg.TMDB.BaseURL),
		Kinopoisk: kinopoisk.New(cfg.Kinopoisk.Token, cfg.Kinopoisk.BaseURL),
		AniList:   anilist.New(""),
		Shikimori: shikimori.New(""),
	}
}
