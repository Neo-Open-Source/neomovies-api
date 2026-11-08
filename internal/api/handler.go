package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"openruntimes/handler/internal/account"
	"openruntimes/handler/internal/calendar"
	"openruntimes/handler/internal/catalog"
	neographql "openruntimes/handler/internal/graphql"
	"openruntimes/handler/internal/media"
	"openruntimes/handler/internal/pages"
	"openruntimes/handler/internal/platform/jsonx"
	"openruntimes/handler/internal/playback"
	"openruntimes/handler/internal/storage"
)

type server struct {
	catalog  *catalog.Service
	pages    *pages.Reader
	playback *playback.Service
	media    *media.Service
	calendar *calendar.Service
	account  *account.Service
	storage  *storage.R2
	logger   *slog.Logger
}

const Version = "4.0.0"

func NewHandler(service *catalog.Service, pageReader *pages.Reader, player *playback.Service, mediaService *media.Service, calendarService *calendar.Service, accountService *account.Service, storageService *storage.R2, logger *slog.Logger) http.Handler {
	instance := &server{catalog: service, pages: pageReader, playback: player, media: mediaService, calendar: calendarService, account: accountService, storage: storageService, logger: logger}

	router := chi.NewRouter()
	router.Use(middleware.Recoverer)
	router.Use(middleware.RealIP)
	router.Use(cors.New(cors.Options{
		AllowedOrigins: []string{"*"},
		AllowedMethods: []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions},
		AllowedHeaders: []string{"Content-Type", "Authorization"},
	}).Handler)

	router.Get("/", instance.health)
	router.Get("/api/v1/health", instance.health)
	router.Get("/openapi.json", instance.openapiJSON)

	graphqlHandler, err := neographql.NewHandler(service, pageReader, player, mediaService, calendarService, logger)
	if err != nil {
		panic("graphql schema is invalid: " + err.Error())
	}
	router.Post("/api/v1/graphql", graphqlHandler.ServeHTTP)
	router.Get("/api/v1/graphql", graphqlHandler.ServeHTTP)
	router.Get("/api/v1/catalog/browse", instance.browse)
	router.Get("/api/v1/catalog/search", instance.search)
	router.Get("/api/v1/catalog/lists/{kind}/{list}", instance.lists)
	router.Get("/api/v1/player/media", instance.player)
	router.Get("/api/v1/media/{type}/{id}", instance.mediaDetail)
	router.Get("/api/v1/media/{type}/{id}/credits", instance.mediaCredits)
	router.Get("/api/v1/media/{type}/{id}/recommendations", instance.mediaRecommendations)
	router.Get("/api/v1/media/{type}/{id}/similar", instance.mediaSimilar)
	router.Get("/api/v1/media/{type}/{id}/related/studio", instance.mediaRelatedStudio)
	router.Get("/api/v1/media/{type}/{id}/related/cast", instance.mediaRelatedCast)
	router.Get("/api/v1/media/{type}/{id}/season/{season}", instance.mediaSeason)
	router.Get("/api/v1/media/{type}/{id}/season/{season}/episode/{episode}", instance.mediaEpisode)
	router.Get("/api/v1/calendar", instance.calendarItems)
	router.Get("/api/v1/calendar/{kind}", instance.calendarKind)
	router.Get("/api/v1/image", instance.image)
	router.Get("/api/v1/person/{id}", instance.person)
	router.Get("/api/v1/person/{id}/credits", instance.personCredits)
	router.Get("/api/v1/collections", instance.collections)
	router.Get("/api/v1/collections/{slug}", instance.collection)
	instance.registerAccountRoutes(router)
	router.NotFound(instance.notFound)

	return router
}

func (s *server) notFound(w http.ResponseWriter, r *http.Request) {
	s.fail(w, appError{status: http.StatusNotFound, message: "Not Found"})
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	s.write(w, "no-store", map[string]any{
		"status":    "ok",
		"version":   Version,
		"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
	})
}

func (s *server) browse(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	sort := query.Get("sort")
	if sort != "" && !catalog.IsBrowseSort(sort) {
		s.fail(w, badRequest("Unknown sort: "+sort))
		return
	}

	kind, err := parseKind(query.Get("kind"))
	if err != nil {
		s.fail(w, err)
		return
	}

	page, err := s.catalog.Browse(r.Context(), catalog.BrowseParams{
		Cursor: query.Get("cursor"),
		Sort:   sort,
		Kind:   kind,
	})
	if err != nil {
		s.fail(w, err)
		return
	}

	s.write(w, catalog.BrowseCacheControl, page)
}

func (s *server) search(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	kind, err := parseKind(query.Get("kind"))
	if err != nil {
		s.fail(w, err)
		return
	}

	params := catalog.SearchParams{
		Query:  query.Get("q"),
		Kind:   kind,
		Genre:  query.Get("genre"),
		Tag:    query.Get("tag"),
		Studio: query.Get("studio"),
		Page:   positiveInt(query.Get("page")),
		Limit:  positiveInt(query.Get("limit")),
	}

	if strings.TrimSpace(params.Query) == "" && (params.Genre != "" || params.Tag != "" || params.Studio != "") {
		target := catalog.KindMovie
		if kind != nil {
			target = *kind
		}
		result, err := s.catalog.Discover(r.Context(), catalog.DiscoverParams{
			Kind:   target,
			List:   catalog.ListPopular,
			Genre:  params.Genre,
			Tag:    params.Tag,
			Studio: params.Studio,
			Page:   params.Page,
			Limit:  params.Limit,
		})
		if err != nil {
			s.fail(w, err)
			return
		}
		s.write(w, catalog.SearchCacheControl, result)
		return
	}

	var result *catalog.SearchResult
	if query.Get("deep") == "1" {
		result, err = s.catalog.Search(r.Context(), params)
	} else {
		result, err = s.catalog.SearchIndex(r.Context(), params)
	}
	if err != nil {
		s.fail(w, err)
		return
	}

	s.write(w, catalog.SearchCacheControl, result)
}

type listPagePayload struct {
	Kind         catalog.Kind   `json:"kind"`
	List         string         `json:"list"`
	Page         int            `json:"page"`
	TotalPages   int            `json:"totalPages"`
	TotalResults int            `json:"totalResults"`
	GeneratedAt  *string        `json:"generatedAt"`
	Items        []catalog.Card `json:"items"`
}

func (s *server) lists(w http.ResponseWriter, r *http.Request) {
	kindValue := chi.URLParam(r, "kind")
	kind, err := parseKind(kindValue)
	if err != nil || kind == nil {
		s.fail(w, badRequest("Unknown kind: "+kindValue))
		return
	}

	list := chi.URLParam(r, "list")
	if !catalog.IsList(list) {
		s.fail(w, badRequest("Unknown list: "+list))
		return
	}

	page := positiveInt(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}

	genre := r.URL.Query().Get("genre")
	tag := r.URL.Query().Get("tag")
	studio := r.URL.Query().Get("studio")
	if genre != "" || tag != "" || studio != "" {
		result, err := s.catalog.Discover(r.Context(), catalog.DiscoverParams{
			Kind:   *kind,
			List:   list,
			Genre:  genre,
			Tag:    tag,
			Studio: studio,
			Page:   page,
		})
		if err != nil {
			s.fail(w, err)
			return
		}
		s.write(w, catalog.ListsCacheControl, listPagePayload{
			Kind:         *kind,
			List:         list,
			Page:         result.Page,
			TotalPages:   result.TotalPages,
			TotalResults: result.TotalResults,
			GeneratedAt:  jsonx.Ptr(catalog.NowISO()),
			Items:        result.Items,
		})
		return
	}

	payload, ok, err := s.pages.Get(r.Context(), fmt.Sprintf("%s:%s:%d", *kind, list, page))
	if err != nil {
		s.fail(w, err)
		return
	}
	if !ok {
		s.write(w, catalog.ListsCacheControl, listPagePayload{
			Kind:  *kind,
			List:  list,
			Page:  page,
			Items: []catalog.Card{},
		})
		return
	}

	s.write(w, catalog.ListsCacheControl, json.RawMessage(payload))
}

func parseKind(value string) (*catalog.Kind, error) {
	if value == "" {
		return nil, nil
	}

	kind := catalog.Kind(value)
	switch kind {
	case catalog.KindMovie, catalog.KindTV, catalog.KindAnime, catalog.KindDorama:
		return &kind, nil
	}

	return nil, badRequest("Unknown kind: " + value)
}

func positiveInt(value string) int {
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 0 {
		return 0
	}
	return parsed
}

func (s *server) player(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	kp := optionalNumber(query.Get("kp"))
	tmdb := optionalNumber(query.Get("tmdb"))
	imdb := optionalText(query.Get("imdb"))
	shikimori := optionalNumber(query.Get("shikimori"))

	if kp == nil && tmdb == nil && imdb == nil && shikimori == nil {
		s.fail(w, badRequest("Provide kp, tmdb, imdb or shikimori"))
		return
	}

	mediaType := optionalText(query.Get("type"))
	if mediaType != nil && *mediaType != "movie" && *mediaType != "tv" {
		s.fail(w, badRequest("type must be movie or tv"))
		return
	}

	media, err := s.playback.Media(r.Context(), playback.Request{
		KPID:        kp,
		TMDBID:      tmdb,
		IMDBID:      imdb,
		ShikimoriID: shikimori,
		Type:        mediaType,
		HideUI:      truthy(query.Get("hideUi"), true),
	})
	if err != nil {
		s.fail(w, err)
		return
	}

	s.write(w, "public, max-age=60, stale-while-revalidate=300", media)
}

func optionalNumber(value string) *float64 {
	if value == "" {
		return nil
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil || parsed <= 0 {
		return nil
	}
	return &parsed
}

func optionalText(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func truthy(value string, fallback bool) bool {
	if value == "" {
		return fallback
	}
	return value == "1" || value == "true"
}

func (s *server) mediaDetail(w http.ResponseWriter, r *http.Request) {
	mediaType, id, err := mediaParams(r)
	if err != nil {
		s.fail(w, err)
		return
	}

	item, err := s.media.Detail(r.Context(), mediaType, id)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.write(w, EdgeCacheControl, item)
}

func (s *server) mediaCredits(w http.ResponseWriter, r *http.Request) {
	mediaType, id, err := mediaParams(r)
	if err != nil {
		s.fail(w, err)
		return
	}

	credits, err := s.media.Credits(r.Context(), mediaType, id)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.write(w, EdgeCacheControl, credits)
}

func mediaParams(r *http.Request) (string, float64, error) {
	mediaType := chi.URLParam(r, "type")
	if mediaType != "movie" && mediaType != "tv" {
		return "", 0, badRequest("type must be movie or tv")
	}

	id, err := strconv.ParseFloat(chi.URLParam(r, "id"), 64)
	if err != nil || id <= 0 {
		return "", 0, badRequest("id must be a positive number")
	}
	return mediaType, id, nil
}

func (s *server) mediaRecommendations(w http.ResponseWriter, r *http.Request) {
	s.mediaList(w, r, s.media.Recommendations)
}

func (s *server) mediaSimilar(w http.ResponseWriter, r *http.Request) {
	s.mediaList(w, r, s.media.Similar)
}

func (s *server) mediaList(
	w http.ResponseWriter,
	r *http.Request,
	fetch func(context.Context, string, float64, int, bool) (media.List, error),
) {
	mediaType, id, err := mediaParams(r)
	if err != nil {
		s.fail(w, err)
		return
	}

	page := positiveInt(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}

	list, err := fetch(r.Context(), mediaType, id, page, truthy(r.URL.Query().Get("resolve"), false))
	if err != nil {
		s.fail(w, err)
		return
	}
	s.write(w, EdgeCacheControl, list)
}

func (s *server) mediaRelatedStudio(w http.ResponseWriter, r *http.Request) {
	s.mediaRelated(w, r, s.media.RelatedByStudio)
}

func (s *server) mediaRelatedCast(w http.ResponseWriter, r *http.Request) {
	s.mediaRelated(w, r, s.media.RelatedByCast)
}

func (s *server) mediaRelated(
	w http.ResponseWriter,
	r *http.Request,
	fetch func(context.Context, string, float64, int, bool) (media.List, error),
) {
	mediaType, id, err := mediaParams(r)
	if err != nil {
		s.fail(w, err)
		return
	}

	page := positiveInt(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}

	list, err := fetch(r.Context(), mediaType, id, page, truthy(r.URL.Query().Get("resolve"), false))
	if err != nil {
		s.fail(w, err)
		return
	}
	s.write(w, EdgeCacheControl, list)
}

func (s *server) mediaSeason(w http.ResponseWriter, r *http.Request) {
	mediaType, id, err := mediaParams(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	if mediaType != "tv" {
		s.fail(w, badRequest("season is only available for tv"))
		return
	}

	season, err := positivePathInt(chi.URLParam(r, "season"))
	if err != nil {
		s.fail(w, err)
		return
	}

	info, err := s.media.Season(r.Context(), id, season)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.write(w, EdgeCacheControl, info)
}

func (s *server) mediaEpisode(w http.ResponseWriter, r *http.Request) {
	mediaType, id, err := mediaParams(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	if mediaType != "tv" {
		s.fail(w, badRequest("episode is only available for tv"))
		return
	}

	season, err := positivePathInt(chi.URLParam(r, "season"))
	if err != nil {
		s.fail(w, err)
		return
	}
	episode, err := positivePathInt(chi.URLParam(r, "episode"))
	if err != nil {
		s.fail(w, err)
		return
	}

	info, err := s.media.Episode(r.Context(), id, season, episode)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.write(w, EdgeCacheControl, info)
}

func positivePathInt(value string) (int, error) {
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return 0, badRequest("path numbers must be positive")
	}
	return parsed, nil
}

func (s *server) person(w http.ResponseWriter, r *http.Request) {
	id, err := positivePathInt(chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, err)
		return
	}

	person, err := s.media.Person(r.Context(), float64(id))
	if err != nil {
		s.fail(w, err)
		return
	}
	s.write(w, EdgeCacheControl, person)
}

func (s *server) personCredits(w http.ResponseWriter, r *http.Request) {
	id, err := positivePathInt(chi.URLParam(r, "id"))
	if err != nil {
		s.fail(w, err)
		return
	}

	query := r.URL.Query()
	filmography, err := s.media.PersonCredits(r.Context(), float64(id), positiveInt(query.Get("page")), positiveInt(query.Get("limit")))
	if err != nil {
		s.fail(w, err)
		return
	}
	s.write(w, EdgeCacheControl, filmography)
}

func (s *server) calendarItems(w http.ResponseWriter, r *http.Request) {
	s.calendarResponse(w, r, r.URL.Query().Get("kind"))
}

func (s *server) calendarKind(w http.ResponseWriter, r *http.Request) {
	s.calendarResponse(w, r, chi.URLParam(r, "kind"))
}

func (s *server) calendarResponse(w http.ResponseWriter, r *http.Request, kind string) {
	if kind != "" && kind != "anime" && kind != "dorama" && kind != "movie" && kind != "tv" {
		s.fail(w, badRequest("Unknown kind: "+kind))
		return
	}

	query := r.URL.Query()
	result, err := s.calendar.Get(r.Context(), calendar.Query{
		Kind:  kind,
		From:  optionalText(query.Get("from")),
		To:    optionalText(query.Get("to")),
		Page:  positiveInt(query.Get("page")),
		Limit: positiveInt(query.Get("limit")),
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	s.write(w, "public, max-age=300, stale-while-revalidate=900", result)
}

func (s *server) collections(w http.ResponseWriter, r *http.Request) {
	collections, err := s.media.Collections(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	s.write(w, "public, max-age=600, stale-while-revalidate=1800", collections)
}

func (s *server) collection(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	page := positiveInt(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}

	result, err := s.media.Collection(r.Context(), slug, page, truthy(r.URL.Query().Get("resolve"), false))
	if err != nil {
		if errors.Is(err, media.ErrCollectionNotFound) {
			s.fail(w, appError{status: http.StatusNotFound, message: "Collection not found"})
			return
		}
		s.fail(w, err)
		return
	}
	s.write(w, "public, max-age=600, stale-while-revalidate=1800", result)
}
