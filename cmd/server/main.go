package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"openruntimes/handler/internal/account"
	"openruntimes/handler/internal/api"
	"openruntimes/handler/internal/app"
	"openruntimes/handler/internal/cache"
	"openruntimes/handler/internal/calendar"
	"openruntimes/handler/internal/catalog"
	"openruntimes/handler/internal/config"
	"openruntimes/handler/internal/media"
	"openruntimes/handler/internal/pages"
	"openruntimes/handler/internal/playback"
	"openruntimes/handler/internal/storage"
	"openruntimes/handler/internal/store"
)

func main() {
	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := store.Open(ctx, cfg.Turso.URL, cfg.Turso.Token)
	if err != nil {
		logger.Error("turso unavailable", "err", err.Error())
		os.Exit(1)
	}
	defer db.Close()

	redis, err := cache.Open(cfg.Upstash.URL, cfg.Upstash.Token)
	if err != nil {
		logger.Warn("redis unavailable, serving from memory and turso", "err", err.Error())
		redis = nil
	}

	providers := app.Providers(cfg)
	service := catalog.NewService(providers, db, logger)
	reader := pages.NewReader(db, redis, logger)
	player := playback.New(providers.Alloha, providers.Kodik)
	mediaService := media.New(providers.TMDB, providers.Kinopoisk, providers.Shikimori, service)
	calendarService := calendar.New(cfg.Kodik.CalendarURL, providers.TMDB, service)
	accountService := account.New(db, cfg.NeoID, cfg.Auth, service)
	storageService := storage.New(cfg.R2)

	server := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           api.NewHandler(service, reader, player, mediaService, calendarService, accountService, storageService, logger),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		logger.Info("listening", "port", cfg.Port)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "err", err.Error())
			os.Exit(1)
		}
	}()

	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown failed", "err", err.Error())
	}
}
