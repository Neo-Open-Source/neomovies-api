// Package handler is the Appwrite Function entrypoint. Appwrite's Go runtime
// builds this module and calls Main for every HTTP request.
package handler

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/open-runtimes/types-for-go/v4/openruntimes"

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

var (
	once    sync.Once
	handler http.Handler
	initErr error
)

func Main(ctx openruntimes.Context) openruntimes.Response {
	once.Do(func() {
		handler, initErr = build(context.Background())
	})
	if initErr != nil {
		return ctx.Res.Text("api initialization failed: "+initErr.Error(), ctx.Res.WithStatusCode(http.StatusInternalServerError))
	}

	request := requestFrom(ctx)
	recorder := newRecorder()
	handler.ServeHTTP(recorder, request)

	headers := map[string]string{}
	for key, values := range recorder.header {
		if len(values) > 0 {
			headers[strings.ToLower(key)] = values[0]
		}
	}
	return ctx.Res.Binary(recorder.body.Bytes(), ctx.Res.WithStatusCode(recorder.status), ctx.Res.WithHeaders(headers))
}

func build(ctx context.Context) (http.Handler, error) {
	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	db, err := store.Open(ctx, cfg.Turso.URL, cfg.Turso.Token)
	if err != nil {
		return nil, err
	}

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

	return api.NewHandler(service, reader, player, mediaService, calendarService, accountService, storageService, logger), nil
}

func requestFrom(ctx openruntimes.Context) *http.Request {
	if ctx.Req.Raw != nil {
		return ctx.Req.Raw
	}

	target := ctx.Req.Path
	if target == "" {
		target = "/"
	}
	if ctx.Req.QueryString != "" {
		target += "?" + ctx.Req.QueryString
	}
	request, err := http.NewRequestWithContext(context.Background(), ctx.Req.Method, target, bytes.NewReader(ctx.Req.BodyBinary()))
	if err != nil {
		request, _ = http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
		return request
	}
	for key, value := range ctx.Req.Headers {
		request.Header.Set(key, value)
	}
	return request
}

type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func newRecorder() *recorder {
	return &recorder{header: http.Header{}, status: http.StatusOK}
}

func (r *recorder) Header() http.Header {
	return r.header
}

func (r *recorder) Write(data []byte) (int, error) {
	return r.body.Write(data)
}

func (r *recorder) WriteHeader(status int) {
	if status > 0 {
		r.status = status
	}
}
