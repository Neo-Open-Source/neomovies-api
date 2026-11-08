package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"openruntimes/handler/internal/account"
	"openruntimes/handler/internal/api"
	"openruntimes/handler/internal/cache"
	"openruntimes/handler/internal/calendar"
	"openruntimes/handler/internal/catalog"
	"openruntimes/handler/internal/config"
	"openruntimes/handler/internal/media"
	"openruntimes/handler/internal/pages"
	"openruntimes/handler/internal/playback"
	"openruntimes/handler/internal/provider/alloha"
	"openruntimes/handler/internal/provider/anilist"
	"openruntimes/handler/internal/provider/kinopoisk"
	"openruntimes/handler/internal/provider/kodik"
	"openruntimes/handler/internal/provider/shikimori"
	"openruntimes/handler/internal/provider/tmdb"
	"openruntimes/handler/internal/storage"
	"openruntimes/handler/internal/store"
)

const kodikListBody = `{
	"results": [{
		"id": "65f000000000000000000001",
		"title": "Фильм из kodik",
		"year": 2024,
		"type": "movie",
		"kinopoisk_id": "123",
		"quality": "WEB-DL",
		"translation": { "id": 1, "title": "Профессиональный", "type": "all" },
		"material_data": {
			"poster_url": "https://img.example/kodik.jpg",
			"description": "Описание kodik",
			"all_genres": ["Драма"],
			"countries": ["США"],
			"kinopoisk_rating": 7.5,
			"kinopoisk_votes": 1000
		}
	}],
	"next_page": "https://kodik-api.com/list?token=secret&next=page2"
}`

const allohaListBody = `{
	"status": "success",
	"data": [{
		"name": "Фильм из alloha",
		"original_name": "Alloha Movie",
		"year": "2023",
		"category_id": "1",
		"genre": "Боевик,Комедия",
		"country": "Россия",
		"poster": "https://img.example/alloha.jpg",
		"quality": "WEB-DL",
		"translation": "Дублированный",
		"rating_kp": "6.5",
		"rating_imdb": "6.0",
		"id_kp": "555",
		"id_imdb": "tt555",
		"token_movie": "tok-555",
		"date": "2024-01-05 12:00:00"
	}],
	"next_page": 2
}`

const kodikEmptyBody = `{"results": []}`
const allohaEmptyBody = `{"status":"success","data":[],"next_page":0}`

const tmdbBody = `{"results":[
	{"id":100,"media_type":"movie","title":"Фильм","original_title":"Film","overview":"Описание",
	 "release_date":"2020-03-01","vote_average":7.5,"vote_count":1200,"poster_path":"/film.jpg","original_language":"en"},
	{"id":200,"media_type":"movie","title":"Другой","original_title":"Other",
	 "release_date":"2021-05-01","vote_average":6.0,"vote_count":30,"poster_path":"/other.jpg","original_language":"en"}
]}`

const kinopoiskBody = `{"films":[
	{"filmId":500,"nameRu":"Фильм","nameEn":"Film","type":"FILM","year":"2020","rating":"7.8",
	 "ratingVoteCount":5000,"posterUrl":"https://kp.example/film.jpg",
	 "genres":[{"genre":"драма"}],"countries":[{"country":"США"}]}
]}`

const anilistEmptyBody = `{"data":{"Page":{"media":[]}}}`

const allohaFilmBody = `{"status":"success","data":{
	"name":"Фильм","original_name":"Film","year":"2020","category_id":"1","genre":"Драма",
	"country":"США","poster":"https://img.example/alloha-film.jpg","quality":"WEB-DL",
	"translation":"Дублированный","rating_kp":"7.8","rating_imdb":"7.6",
	"id_kp":"500","id_imdb":"tt500","token_movie":"tok-500","date":"2024-02-01 10:00:00"
}}`

const kodikFilmBody = `{"results":[{
	"id":"k-500","title":"Фильм","type":"movie","year":2020,"kinopoisk_id":"500","imdb_id":"tt500",
	"material_data":{"poster_url":"https://img.example/kodik-film.jpg","kinopoisk_rating":7.8,"all_genres":["Драма"],"countries":["США"]}
}]}`

type envelope struct {
	Success bool            `json:"success"`
	Error   string          `json:"error"`
	Data    json.RawMessage `json:"data"`
}

type apiResponse struct {
	status       int
	cacheControl string
	body         envelope
}

type browseBody struct {
	Items []struct {
		Key    string  `json:"key"`
		Title  string  `json:"title"`
		Rating float64 `json:"rating"`
	} `json:"items"`
	NextCursor *string `json:"nextCursor"`
	HasMore    bool    `json:"hasMore"`
}

type searchBody struct {
	Items []struct {
		Key       string  `json:"key"`
		Title     string  `json:"title"`
		Rating    float64 `json:"rating"`
		Available bool    `json:"available"`
		Status    string  `json:"status"`
	} `json:"items"`
	Page         int             `json:"page"`
	TotalPages   int             `json:"totalPages"`
	TotalResults int             `json:"totalResults"`
	GeneratedAt  json.RawMessage `json:"generatedAt"`
}

type handlers struct {
	tmdb      http.HandlerFunc
	kinopoisk http.HandlerFunc
	shikimori http.HandlerFunc
	anilist   http.HandlerFunc
	kodik     http.HandlerFunc
	alloha    http.HandlerFunc
}

type sink struct {
	mu    sync.Mutex
	items []*http.Request
}

func (s *sink) add(request *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items = append(s.items, request)
}

func (s *sink) count() int {
	return len(s.items)
}

func (s *sink) first() *http.Request {
	return s.items[0]
}

func (s *sink) hasKey(key string) bool {
	for _, request := range s.items {
		if _, ok := request.URL.Query()[key]; ok {
			return true
		}
	}
	return false
}

func (s *sink) hasParam(key, value string) bool {
	for _, request := range s.items {
		if request.URL.Query().Get(key) == value {
			return true
		}
	}
	return false
}

type recorded struct {
	tmdb      *sink
	kinopoisk *sink
	shikimori *sink
	anilist   *sink
	kodik     *sink
	alloha    *sink
}

func newService(t *testing.T, sources handlers, verdicts store.Repository) (*catalog.Service, *recorded, catalog.Providers) {
	t.Helper()

	calls := &recorded{
		tmdb:      &sink{},
		kinopoisk: &sink{},
		shikimori: &sink{},
		anilist:   &sink{},
		kodik:     &sink{},
		alloha:    &sink{},
	}
	tmdbServer := httptest.NewServer(record(t, sources.tmdb, calls.tmdb))
	t.Cleanup(tmdbServer.Close)
	kinopoiskServer := httptest.NewServer(record(t, sources.kinopoisk, calls.kinopoisk))
	t.Cleanup(kinopoiskServer.Close)
	shikimoriServer := httptest.NewServer(record(t, sources.shikimori, calls.shikimori))
	t.Cleanup(shikimoriServer.Close)
	anilistServer := httptest.NewServer(record(t, sources.anilist, calls.anilist))
	t.Cleanup(anilistServer.Close)
	kodikServer := httptest.NewServer(record(t, sources.kodik, calls.kodik))
	t.Cleanup(kodikServer.Close)
	allohaServer := httptest.NewServer(record(t, sources.alloha, calls.alloha))
	t.Cleanup(allohaServer.Close)

	providers := catalog.Providers{
		Alloha:    alloha.New("token", allohaServer.URL),
		Kodik:     kodik.New("token", kodikServer.URL),
		TMDB:      tmdb.New("key", "", tmdbServer.URL),
		Kinopoisk: kinopoisk.New("token", kinopoiskServer.URL),
		AniList:   anilist.New(anilistServer.URL),
		Shikimori: shikimori.New(shikimoriServer.URL),
	}
	service := catalog.NewService(providers, verdicts, slog.New(slog.NewTextHandler(io.Discard, nil)))

	return service, calls, providers
}

func record(t *testing.T, handler http.HandlerFunc, sink *sink) http.HandlerFunc {
	t.Helper()

	if handler == nil {
		handler = func(w http.ResponseWriter, r *http.Request) {
			t.Errorf("unexpected upstream call: %s", r.URL.Path)
			http.Error(w, "unexpected", http.StatusInternalServerError)
		}
	}

	return func(w http.ResponseWriter, r *http.Request) {
		sink.add(r)
		handler(w, r)
	}
}

func scripted(t *testing.T, bodies ...string) http.HandlerFunc {
	index := 0

	return func(w http.ResponseWriter, r *http.Request) {
		if index >= len(bodies) {
			t.Errorf("unexpected extra call %s #%d", r.URL.Path, index+1)
			http.Error(w, "out of fixtures", http.StatusInternalServerError)
			return
		}
		io.WriteString(w, bodies[index])
		index++
	}
}

func searchSources() handlers {
	return handlers{
		tmdb:      func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, tmdbBody) },
		kinopoisk: func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, kinopoiskBody) },
		shikimori: func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "[]") },
		anilist:   func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, anilistEmptyBody) },
		alloha: func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("kp") == "500" {
				io.WriteString(w, allohaFilmBody)
				return
			}
			io.WriteString(w, `{"status":"error","error_info":"not movie"}`)
		},
		kodik: func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("kinopoisk_id") == "500" {
				io.WriteString(w, kodikFilmBody)
				return
			}
			io.WriteString(w, kodikEmptyBody)
		},
	}
}

type env struct {
	service  *catalog.Service
	calls    *recorded
	store    *store.Store
	pages    *pages.Reader
	playback *playback.Service
	media    *media.Service
	calendar *calendar.Service
	account  *account.Service
	storage  *storage.R2
	deleted  *[]string
}

func newEnv(t *testing.T, sources handlers) *env {
	t.Helper()

	db := openTestStore(t)
	service, calls, providers := newService(t, sources, db)
	redis := newFakeRedis(t)
	deletedAssets := []string{}
	fakeS3 := fakeS3Server(t, &deletedAssets)

	return &env{
		service:  service,
		calls:    calls,
		store:    db,
		pages:    pages.NewReader(db, redis, slog.New(slog.NewTextHandler(io.Discard, nil))),
		playback: playback.New(providers.Alloha, providers.Kodik),
		media:    media.New(providers.TMDB, providers.Kinopoisk, providers.Shikimori, service),
		calendar: calendar.New("", providers.TMDB, service),
		deleted:  &deletedAssets,
		storage: storage.New(config.R2{
			Endpoint:      fakeS3.URL,
			AccountID:     "account",
			AccessKey:     "access",
			SecretKey:     "secret",
			Bucket:        "bucket",
			PublicBaseURL: "https://cdn.example",
		}),
		account: account.New(db, fakeNeoID(t), config.Auth{
			JWTSecret:  "test-secret-test-secret-test-secret",
			Issuer:     "neowatch",
			Audience:   "neowatch-api",
			AccessTTL:  15 * time.Minute,
			RefreshTTL: 24 * time.Hour,
		}, service),
	}
}

func (e *env) serve(t *testing.T, target string) apiResponse {
	t.Helper()

	recorder := httptest.NewRecorder()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	api.NewHandler(e.service, e.pages, e.playback, e.media, e.calendar, e.account, e.storage, logger).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, nil))

	response := apiResponse{status: recorder.Code, cacheControl: recorder.Header().Get("Cache-Control")}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response.body); err != nil {
		t.Fatalf("decode response: %v (body=%s)", err, recorder.Body.String())
	}
	return response
}

func fakeNeoID(t *testing.T) config.NeoID {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/oauth/token" {
			io.WriteString(w, `{"access_token":"neo-access"}`)
			return
		}
		io.WriteString(w, `{"data":{"id":"neo-1","email":"emily@example.com","displayName":"Emily","username":"emilumiq","avatar":"https://img.example/a.jpg"}}`)
	}))
	t.Cleanup(server.Close)

	return config.NeoID{
		URL:          server.URL,
		ClientID:     "client",
		ClientSecret: "secret",
		RedirectURI:  "https://app.example/auth/callback",
	}
}

func fakeS3Server(t *testing.T, deleted *[]string) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			*deleted = append(*deleted, strings.TrimPrefix(r.URL.Path, "/bucket/"))
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	return server
}

func (e *env) request(t *testing.T, method, target, token string, body any) apiResponse {
	t.Helper()

	var reader *bytes.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("encode body: %v", err)
		}
		reader = bytes.NewReader(payload)
	} else {
		reader = bytes.NewReader(nil)
	}

	request := httptest.NewRequest(method, target, reader)
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	recorder := httptest.NewRecorder()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	api.NewHandler(e.service, e.pages, e.playback, e.media, e.calendar, e.account, e.storage, logger).ServeHTTP(recorder, request)

	response := apiResponse{status: recorder.Code, cacheControl: recorder.Header().Get("Cache-Control")}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response.body); err != nil {
		t.Fatalf("decode response: %v (body=%s)", err, recorder.Body.String())
	}
	return response
}

func openTestStore(t *testing.T) *store.Store {
	t.Helper()

	path := filepath.Join(t.TempDir(), "neowatch.db")
	db, err := store.Open(context.Background(), "file:"+path, "")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func newFakeRedis(t *testing.T) *cache.Cache {
	t.Helper()

	values := map[string]string{}
	var mu sync.Mutex

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var args []string
		if err := json.NewDecoder(r.Body).Decode(&args); err != nil || len(args) < 2 {
			http.Error(w, "bad command", http.StatusBadRequest)
			return
		}

		mu.Lock()
		defer mu.Unlock()

		switch args[0] {
		case "GET":
			value, ok := values[args[1]]
			if !ok {
				json.NewEncoder(w).Encode(map[string]any{"result": nil})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"result": value})
		case "SET":
			values[args[1]] = args[2]
			json.NewEncoder(w).Encode(map[string]any{"result": "OK"})
		default:
			json.NewEncoder(w).Encode(map[string]any{"error": "unsupported"})
		}
	}))
	t.Cleanup(server.Close)

	client, err := cache.Open(server.URL, "token")
	if err != nil {
		t.Fatalf("open cache: %v", err)
	}
	return client
}

func decodeData[T any](t *testing.T, raw json.RawMessage) T {
	t.Helper()

	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("decode data: %v (raw=%s)", err, string(raw))
	}
	return value
}

func pointerTo(value string) *string {
	return &value
}

func TestBrowsePagesBothProvidersAndInterleaves(t *testing.T) {
	env := newEnv(t, handlers{
		kodik:  scripted(t, kodikListBody, kodikEmptyBody),
		alloha: scripted(t, allohaListBody, allohaEmptyBody),
	})

	response := env.serve(t, "/api/v1/catalog/browse")
	if response.status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", response.status, response.body.Error)
	}
	if response.cacheControl != catalog.BrowseCacheControl {
		t.Errorf("cache-control = %q, want %q", response.cacheControl, catalog.BrowseCacheControl)
	}

	page := decodeData[browseBody](t, response.body.Data)
	if len(page.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(page.Items))
	}
	if page.Items[0].Key != "kp_555" || page.Items[1].Key != "kp_123" {
		t.Errorf("keys = %s, %s, want alloha first", page.Items[0].Key, page.Items[1].Key)
	}
	if page.Items[0].Rating != 6.5 || page.Items[1].Rating != 7.5 {
		t.Errorf("ratings = %v, %v", page.Items[0].Rating, page.Items[1].Rating)
	}
	if page.HasMore || page.NextCursor != nil {
		t.Errorf("hasMore = %v, nextCursor = %v, want exhausted feed", page.HasMore, page.NextCursor)
	}

	if env.calls.kodik.count() != 2 || env.calls.alloha.count() != 2 {
		t.Fatalf("calls kodik=%d alloha=%d, want 2 and 2", env.calls.kodik.count(), env.calls.alloha.count())
	}

	first := env.calls.kodik.first().URL.Query()
	if got := first.Get("sort"); got != "views_count" {
		t.Errorf("kodik sort = %q, want views_count", got)
	}
	if _, ok := first["next"]; ok {
		t.Error("first kodik page must not send next")
	}
	if got := env.calls.kodik.items[1].URL.Query().Get("next"); got != "page2" {
		t.Errorf("second kodik page next = %q, want page2", got)
	}

	if _, ok := env.calls.alloha.first().URL.Query()["list"]; !ok {
		t.Error("alloha list flag missing")
	}
	if got := env.calls.alloha.first().URL.Query().Get("page"); got != "1" {
		t.Errorf("first alloha page = %q, want 1", got)
	}
}

func TestBrowseContinuesFromCursor(t *testing.T) {
	env := newEnv(t, handlers{
		kodik:  scripted(t, kodikEmptyBody),
		alloha: scripted(t, allohaEmptyBody),
	})

	cursor := catalog.EncodeBrowseCursor(catalog.BrowseCursor{AllohaPage: 4, KodikNext: pointerTo("page9")})
	response := env.serve(t, "/api/v1/catalog/browse?cursor="+url.QueryEscape(cursor))
	if response.status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", response.status, response.body.Error)
	}

	if got := env.calls.alloha.first().URL.Query().Get("page"); got != "4" {
		t.Errorf("alloha page = %q, want 4", got)
	}
	if got := env.calls.kodik.first().URL.Query().Get("next"); got != "page9" {
		t.Errorf("kodik next = %q, want page9", got)
	}
}

func TestBrowseExhaustedCursorStopsCallingKodik(t *testing.T) {
	env := newEnv(t, handlers{alloha: scripted(t, allohaEmptyBody)})

	cursor := catalog.EncodeBrowseCursor(catalog.BrowseCursor{AllohaPage: 2, KodikNext: pointerTo("")})
	response := env.serve(t, "/api/v1/catalog/browse?cursor="+url.QueryEscape(cursor))
	if response.status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", response.status, response.body.Error)
	}
	if env.calls.kodik.count() != 0 {
		t.Errorf("kodik called %d times, want 0", env.calls.kodik.count())
	}
}

func TestBrowseRejectsUnknownSortAndKind(t *testing.T) {
	env := newEnv(t, handlers{})

	for _, target := range []string{"/api/v1/catalog/browse?sort=popularity", "/api/v1/catalog/browse?kind=cartoon"} {
		response := env.serve(t, target)
		if response.status != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400", target, response.status)
		}
		if response.body.Success || response.body.Error == "" {
			t.Errorf("%s body = %+v, want error message", target, response.body)
		}
	}

	if env.calls.kodik.count()+env.calls.alloha.count() != 0 {
		t.Error("invalid request must not reach providers")
	}
}

func TestBrowseMapsUpstreamFailures(t *testing.T) {
	cases := []struct {
		upstream int
		status   int
		message  string
	}{
		{http.StatusNotFound, http.StatusNotFound, "Not Found"},
		{http.StatusInternalServerError, http.StatusBadGateway, "Upstream service unavailable"},
	}

	for _, testCase := range cases {
		env := newEnv(t, handlers{
			kodik: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "boom", testCase.upstream)
			},
			alloha: func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, allohaEmptyBody)
			},
		})

		response := env.serve(t, "/api/v1/catalog/browse")
		if response.status != testCase.status {
			t.Errorf("upstream %d: status = %d, want %d", testCase.upstream, response.status, testCase.status)
		}
		if response.body.Error != testCase.message {
			t.Errorf("upstream %d: error = %q, want %q", testCase.upstream, response.body.Error, testCase.message)
		}
	}
}

func TestSearchMergesMetadataAndResolvesAvailability(t *testing.T) {
	env := newEnv(t, searchSources())

	response := env.serve(t, "/api/v1/catalog/search?deep=1&q=Фильм")
	if response.status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", response.status, response.body.Error)
	}
	if response.cacheControl != catalog.SearchCacheControl {
		t.Errorf("cache-control = %q, want %q", response.cacheControl, catalog.SearchCacheControl)
	}

	result := decodeData[searchBody](t, response.body.Data)
	if len(result.Items) != 2 {
		t.Fatalf("items = %d, want 2: %s", len(result.Items), string(response.body.Data))
	}

	available := result.Items[0]
	if available.Key != "kp_500" || !available.Available {
		t.Errorf("first item = %+v, want available kp_500", available)
	}
	if available.Rating != 7.8 {
		t.Errorf("first rating = %v, want provider 7.8", available.Rating)
	}
	if result.Items[1].Available {
		t.Errorf("second item marked available: %+v", result.Items[1])
	}
	if result.TotalResults != 2 || result.TotalPages != 1 {
		t.Errorf("pagination = %d/%d, want 2/1", result.TotalResults, result.TotalPages)
	}
	if string(result.GeneratedAt) == "null" || len(result.GeneratedAt) == 0 {
		t.Errorf("generatedAt = %s, want an ISO timestamp", string(result.GeneratedAt))
	}

	if !env.calls.kodik.hasParam("kinopoisk_id", "500") {
		t.Error("kodik was never asked for kinopoisk_id=500")
	}
	if !env.calls.alloha.hasParam("kp", "500") {
		t.Error("alloha was never asked for kp=500")
	}
	if env.calls.tmdb.count() < 1 || env.calls.kinopoisk.count() != 1 {
		t.Errorf("metadata calls tmdb=%d kinopoisk=%d, want tmdb>=1 and kinopoisk=1", env.calls.tmdb.count(), env.calls.kinopoisk.count())
	}
}

func TestSearchKeepsUnavailableMetadata(t *testing.T) {
	sources := searchSources()
	sources.alloha = func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"status":"error","error_info":"not movie"}`)
	}
	sources.kodik = func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, kodikEmptyBody)
	}

	env := newEnv(t, sources)

	result := decodeData[searchBody](t, env.serve(t, "/api/v1/catalog/search?deep=1&q=Фильм").body.Data)
	if len(result.Items) == 0 {
		t.Fatal("search dropped every item")
	}
	if result.Items[0].Available {
		t.Errorf("item marked available: %+v", result.Items[0])
	}
	if result.Items[0].Key != "kp_500" {
		t.Errorf("key = %q, want kp_500 from metadata", result.Items[0].Key)
	}
	if result.Items[0].Rating != 7.8 {
		t.Errorf("rating = %v, want kinopoisk 7.8", result.Items[0].Rating)
	}
}

func TestSearchSurvivesSingleSourceFailure(t *testing.T) {
	sources := searchSources()
	sources.kinopoisk = func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}

	env := newEnv(t, sources)

	response := env.serve(t, "/api/v1/catalog/search?deep=1&q=Фильм")
	if response.status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", response.status, response.body.Error)
	}
	if env.calls.kinopoisk.count() != 1 {
		t.Errorf("kinopoisk calls = %d, want 1", env.calls.kinopoisk.count())
	}

	result := decodeData[searchBody](t, response.body.Data)
	if len(result.Items) == 0 {
		t.Fatal("tmdb results were lost after kinopoisk failure")
	}
}

func TestSearchFailsWhenEverySourceFails(t *testing.T) {
	failing := func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}

	env := newEnv(t, handlers{
		tmdb:      failing,
		kinopoisk: failing,
		shikimori: failing,
		anilist:   failing,
		kodik:     failing,
	})

	response := env.serve(t, "/api/v1/catalog/search?deep=1&q=Фильм")
	if response.status != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", response.status)
	}
	if response.body.Error != "Upstream service unavailable" {
		t.Errorf("error = %q", response.body.Error)
	}
}

func TestSearchFiltersByKind(t *testing.T) {
	env := newEnv(t, searchSources())

	response := env.serve(t, "/api/v1/catalog/search?deep=1&q=Фильм&kind=anime")
	if response.status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", response.status, response.body.Error)
	}

	result := decodeData[searchBody](t, response.body.Data)
	if len(result.Items) != 0 {
		t.Errorf("items = %d, want 0 for anime filter over movie metadata", len(result.Items))
	}
	if env.calls.kodik.hasKey("kinopoisk_id") || env.calls.alloha.hasKey("kp") || env.calls.alloha.hasKey("tmdb") {
		t.Error("availability must not be checked when no candidate matches the kind")
	}
}

func TestSearchPagesMetadataSources(t *testing.T) {
	env := newEnv(t, searchSources())

	response := env.serve(t, "/api/v1/catalog/search?deep=1&q=Фильм&page=2")
	if response.status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", response.status, response.body.Error)
	}

	if got := env.calls.tmdb.first().URL.Query().Get("page"); got != "2" {
		t.Errorf("tmdb page = %q, want 2", got)
	}
	if got := env.calls.kinopoisk.first().URL.Query().Get("page"); got != "2" {
		t.Errorf("kinopoisk page = %q, want 2", got)
	}

	result := decodeData[searchBody](t, response.body.Data)
	if result.Page != 2 {
		t.Errorf("page = %d, want 2", result.Page)
	}
}

func TestSearchWithoutQueryReturnsEmptyPage(t *testing.T) {
	env := newEnv(t, handlers{})

	response := env.serve(t, "/api/v1/catalog/search?deep=1")
	result := decodeData[searchBody](t, response.body.Data)
	if result.Items == nil {
		t.Error("items must be an empty array, not null")
	}
	if result.TotalResults != 0 || result.TotalPages != 0 {
		t.Errorf("empty search = %d/%d, want 0/0", result.TotalResults, result.TotalPages)
	}
	if env.calls.tmdb.count()+env.calls.kodik.count()+env.calls.alloha.count() != 0 {
		t.Error("empty query must not reach any upstream")
	}
}

func TestHealth(t *testing.T) {
	env := newEnv(t, handlers{})

	response := env.serve(t, "/api/v1/health")
	if response.status != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.status)
	}
	if response.cacheControl != "no-store" {
		t.Errorf("cache-control = %q, want no-store", response.cacheControl)
	}

	data := decodeData[struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}](t, response.body.Data)
	if data.Status != "ok" || data.Version != api.Version {
		t.Errorf("health = %+v", data)
	}
}

func TestUnknownRouteReturnsNotFound(t *testing.T) {
	env := newEnv(t, handlers{})

	response := env.serve(t, "/api/v1/nothing")
	if response.status != http.StatusNotFound {
		t.Errorf("status = %d, want 404", response.status)
	}
}

func TestSearchResolvesKodikAfterAllohaLearnsIDs(t *testing.T) {
	sources := handlers{
		tmdb: func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, `{"results":[{"id":300,"media_type":"movie","title":"Только TMDB",
				"release_date":"2019-01-01","vote_average":6.5,"poster_path":"/tmdb-only.jpg","original_language":"en"}]}`)
		},
		kinopoisk: func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{"films":[]}`) },
		shikimori: func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "[]") },
		anilist:   func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, anilistEmptyBody) },
		alloha:    func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, allohaFilmBody) },
		kodik:     func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, kodikFilmBody) },
	}

	env := newEnv(t, sources)

	result := decodeData[searchBody](t, env.serve(t, "/api/v1/catalog/search?deep=1&q="+url.QueryEscape("Только TMDB")).body.Data)
	if len(result.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(result.Items))
	}
	if !result.Items[0].Available {
		t.Errorf("item marked unavailable: %+v", result.Items[0])
	}
	if !env.calls.alloha.hasParam("tmdb", "300") {
		t.Error("alloha was not asked by tmdb id")
	}
	if !env.calls.kodik.hasParam("kinopoisk_id", "500") {
		t.Error("kodik was not asked with the kinopoisk id learned from alloha")
	}
}

type listsBody struct {
	Kind         string `json:"kind"`
	List         string `json:"list"`
	Page         int    `json:"page"`
	TotalPages   int    `json:"totalPages"`
	TotalResults int    `json:"totalResults"`
	Items        []struct {
		Key       string `json:"key"`
		Title     string `json:"title"`
		Available bool   `json:"available"`
	} `json:"items"`
}

func TestListsServePrecomputedPage(t *testing.T) {
	env := newEnv(t, handlers{})

	payload := `{"kind":"movie","list":"popular","page":1,"totalPages":20,"totalResults":2,` +
		`"generatedAt":"2026-11-06T00:00:00.000Z","items":[` +
		`{"key":"kp_1","title":"Фильм","available":true},{"key":"kp_2","title":"Другой","available":false}]}`

	if err := env.store.SavePages(context.Background(), []store.Page{{
		ID:          "movie:popular:1",
		Payload:     []byte(payload),
		GeneratedAt: "2026-11-06T00:00:00.000Z",
	}}); err != nil {
		t.Fatalf("seed page: %v", err)
	}

	response := env.serve(t, "/api/v1/catalog/lists/movie/popular?page=1")
	if response.status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", response.status, response.body.Error)
	}
	if response.cacheControl != catalog.ListsCacheControl {
		t.Errorf("cache-control = %q, want %q", response.cacheControl, catalog.ListsCacheControl)
	}

	page := decodeData[listsBody](t, response.body.Data)
	if page.Kind != "movie" || page.List != "popular" || page.Page != 1 {
		t.Errorf("page = %+v", page)
	}
	if len(page.Items) != 2 || page.Items[0].Key != "kp_1" || !page.Items[0].Available {
		t.Errorf("items = %+v", page.Items)
	}
	if page.TotalPages != 20 {
		t.Errorf("totalPages = %d, want 20", page.TotalPages)
	}
}

func TestListsMissingPageIsEmpty(t *testing.T) {
	env := newEnv(t, handlers{})

	response := env.serve(t, "/api/v1/catalog/lists/tv/top?page=999")
	if response.status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", response.status, response.body.Error)
	}

	page := decodeData[listsBody](t, response.body.Data)
	if page.Items == nil {
		t.Error("items must be an empty array, not null")
	}
	if len(page.Items) != 0 || page.TotalPages != 0 || page.Page != 999 {
		t.Errorf("page = %+v, want an empty page 999", page)
	}
}

func TestListsRejectUnknownKindOrList(t *testing.T) {
	env := newEnv(t, handlers{})

	for _, target := range []string{"/api/v1/catalog/lists/cartoon/popular", "/api/v1/catalog/lists/movie/weekly"} {
		response := env.serve(t, target)
		if response.status != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400", target, response.status)
		}
	}
}

func TestListsUseCacheOnSecondRead(t *testing.T) {
	env := newEnv(t, handlers{})

	payload := `{"kind":"tv","list":"popular","page":1,"totalPages":1,"totalResults":1,` +
		`"generatedAt":"2026-11-06T00:00:00.000Z","items":[{"key":"kp_9","title":"Сериал","available":true}]}`
	if err := env.store.SavePages(context.Background(), []store.Page{{
		ID:      "tv:popular:1",
		Payload: []byte(payload),
	}}); err != nil {
		t.Fatalf("seed page: %v", err)
	}

	first := env.serve(t, "/api/v1/catalog/lists/tv/popular?page=1")
	second := env.serve(t, "/api/v1/catalog/lists/tv/popular?page=1")

	if first.status != http.StatusOK || second.status != http.StatusOK {
		t.Fatalf("statuses = %d, %d", first.status, second.status)
	}
	if string(first.body.Data) != string(second.body.Data) {
		t.Errorf("cached response differs: %s vs %s", first.body.Data, second.body.Data)
	}
}

const kodikOnlyBody = `{"results":[{
	"id":"k-777","title":"Только Кодик","type":"movie","year":2023,"kinopoisk_id":"777","link":"//kodik.example/play",
	"quality":"WEB-DL",
	"material_data":{"poster_url":"https://img.example/kodik-only.jpg","kinopoisk_rating":6.5,"all_genres":["Драма"],"countries":["США"]}
}]}`

const kodikAnonsBody = `{"results":[{
	"id":"k-888","title":"Скоро Выйдет","type":"serial","year":2027,"kinopoisk_id":"888",
	"material_data":{"poster_url":"https://img.example/anons.jpg","kinopoisk_rating":0,"all_status":"anons","countries":["Россия"]}
}]}`

const kodikGarbageBody = `{"results":[{
	"id":"k-999","title":"Коробка","type":"movie","year":2015,"kinopoisk_id":"999","link":"//kodik.example/play",
	"material_data":{"poster_url":"https://img.example/box.jpg","kinopoisk_rating":5.0}
}]}`

func kodikSearch(titleBody, idBody string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("title") != "" {
			io.WriteString(w, titleBody)
			return
		}
		if r.URL.Query().Get("kinopoisk_id") != "" {
			io.WriteString(w, idBody)
			return
		}
		io.WriteString(w, kodikEmptyBody)
	}
}

func metadataEmpty() handlers {
	return handlers{
		tmdb:      func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{"results":[]}`) },
		kinopoisk: func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{"films":[]}`) },
		shikimori: func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "[]") },
		anilist:   func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, anilistEmptyBody) },
		alloha: func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, `{"status":"error","error_info":"not movie"}`)
		},
	}
}

func TestSearchFindsTitleOnlyInKodik(t *testing.T) {
	sources := metadataEmpty()
	sources.kodik = kodikSearch(kodikOnlyBody, kodikOnlyBody)
	env := newEnv(t, sources)

	result := decodeData[searchBody](t, env.serve(t, "/api/v1/catalog/search?deep=1&q="+url.QueryEscape("Только Кодик")).body.Data)
	if len(result.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(result.Items))
	}
	if result.Items[0].Key != "kp_777" || !result.Items[0].Available {
		t.Errorf("item = %+v, want playable kp_777", result.Items[0])
	}
}

func TestSearchDropsKodikFuzzyGarbage(t *testing.T) {
	sources := metadataEmpty()
	sources.kodik = kodikSearch(kodikGarbageBody, kodikGarbageBody)
	env := newEnv(t, sources)

	result := decodeData[searchBody](t, env.serve(t, "/api/v1/catalog/search?deep=1&q="+url.QueryEscape("Хоббит")).body.Data)
	if len(result.Items) != 0 {
		t.Errorf("items = %d, want the unmatched Kodik hit dropped: %+v", len(result.Items), result.Items)
	}
}

func TestSearchKeepsKodikAnonsAsComingSoon(t *testing.T) {
	sources := metadataEmpty()
	sources.kodik = kodikSearch(kodikAnonsBody, kodikAnonsBody)
	env := newEnv(t, sources)

	result := decodeData[searchBody](t, env.serve(t, "/api/v1/catalog/search?deep=1&q="+url.QueryEscape("Скоро Выйдет")).body.Data)
	if len(result.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(result.Items))
	}
	item := result.Items[0]
	if item.Available {
		t.Errorf("anons marked playable: %+v", item)
	}
	if item.Status != "anons" {
		t.Errorf("status = %q, want anons", item.Status)
	}
}

func TestSearchIndexIsInstantAndOffline(t *testing.T) {
	env := newEnv(t, handlers{})

	payload := `{"key":"kp_42","kind":"movie","title":"Индексный Фильм","year":2020,` +
		`"poster":"https://img.example/index.jpg","rating":7.5,"votes":900,"available":true}`
	if err := env.store.SaveSearchDocs(context.Background(), []store.SearchDoc{{
		Key:       "kp_42",
		Kind:      "movie",
		Title:     "индексный фильм",
		Terms:     []string{"индексный", "фильм"},
		Votes:     900,
		Available: true,
		Payload:   []byte(payload),
		UpdatedAt: "2026-11-06T00:00:00.000Z",
	}}); err != nil {
		t.Fatalf("seed docs: %v", err)
	}

	response := env.serve(t, "/api/v1/catalog/search?q="+url.QueryEscape("индексный"))
	if response.status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", response.status, response.body.Error)
	}

	result := decodeData[searchBody](t, response.body.Data)
	if len(result.Items) != 1 || result.Items[0].Key != "kp_42" || !result.Items[0].Available {
		t.Fatalf("items = %+v", result.Items)
	}

	if env.calls.tmdb.count()+env.calls.kodik.count()+env.calls.alloha.count() != 0 {
		t.Error("indexed search must not touch metadata or providers")
	}
}

func TestSearchIndexReturnsEmptyForUnknownQuery(t *testing.T) {
	env := newEnv(t, handlers{})

	response := env.serve(t, "/api/v1/catalog/search?q="+url.QueryEscape("ничего такого"))
	result := decodeData[searchBody](t, response.body.Data)
	if len(result.Items) != 0 || result.TotalPages != 0 {
		t.Errorf("result = %+v, want empty", result)
	}
	if env.calls.tmdb.count()+env.calls.kodik.count() != 0 {
		t.Error("empty index hit must not fall back to the network")
	}
}

func TestPlaybackReturnsIframeSources(t *testing.T) {
	env := newEnv(t, handlers{
		alloha: func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("kp") != "500" {
				io.WriteString(w, `{"status":"error","error_info":"not movie"}`)
				return
			}
			io.WriteString(w, `{"status":"success","data":{
				"name":"Плеер","category_id":"1","id_kp":"500","iframe":"//alloha.example/play/500",
				"quality":"WEB-DL","translation":"Дублированный"}}`)
		},
		kodik: func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{"results":[]}`) },
	})

	response := env.serve(t, "/api/v1/player/media?kp=500&hideUi=1")
	if response.status != http.StatusOK {
		t.Fatalf("status = %d (%s)", response.status, response.body.Error)
	}

	media := decodeData[struct {
		Kind    string `json:"kind"`
		Seasons []struct {
			Episodes []struct {
				Translations []struct {
					Qualities []struct {
						Providers []struct {
							Provider string `json:"provider"`
							URL      string `json:"url"`
						} `json:"providers"`
					} `json:"qualities"`
				} `json:"translations"`
			} `json:"episodes"`
		} `json:"seasons"`
	}](t, response.body.Data)

	if media.Kind != "movie" {
		t.Errorf("kind = %q, want movie", media.Kind)
	}
	if len(media.Seasons) != 1 || len(media.Seasons[0].Episodes) != 1 {
		t.Fatalf("seasons = %+v", media.Seasons)
	}
	providers := media.Seasons[0].Episodes[0].Translations[0].Qualities[0].Providers
	if len(providers) != 1 || providers[0].Provider != "alloha" {
		t.Fatalf("providers = %+v", providers)
	}
	if !strings.Contains(providers[0].URL, "hidden=season%2Cepisode%2Ctranslation") {
		t.Errorf("url = %q, want hidden params", providers[0].URL)
	}
}

func TestMediaDetailAttachesAvailability(t *testing.T) {
	env := newEnv(t, handlers{
		tmdb: func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/credits") {
				io.WriteString(w, `{"cast":[],"crew":[]}`)
				return
			}
			io.WriteString(w, `{"id":550,"title":"Бойцовский клуб","original_title":"Fight Club",
				"overview":"Описание","poster_path":"/p.jpg","backdrop_path":"/b.jpg",
				"release_date":"1999-10-15","runtime":139,"vote_average":8.4,"vote_count":1000,
				"popularity":50,"genres":[{"id":18,"name":"Драма"}],"imdb_id":"tt500"}`)
		},
		alloha: func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, allohaFilmBody) },
		kodik:  func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, kodikEmptyBody) },
	})

	response := env.serve(t, "/api/v1/media/movie/550")
	if response.status != http.StatusOK {
		t.Fatalf("status = %d (%s)", response.status, response.body.Error)
	}

	item := decodeData[struct {
		MediaType string  `json:"mediaType"`
		Title     string  `json:"title"`
		Poster    *string `json:"poster"`
		IMDBID    *string `json:"imdbId"`
		Available bool    `json:"available"`
		Runtime   float64 `json:"runtime"`
		Genres    []struct {
			Name string `json:"name"`
		} `json:"genres"`
	}](t, response.body.Data)

	if item.MediaType != "movie" || item.Title != "Бойцовский клуб" {
		t.Errorf("item = %+v", item)
	}
	if item.Poster == nil || !strings.Contains(*item.Poster, "w500") {
		t.Errorf("poster = %v", item.Poster)
	}
	if !item.Available {
		t.Error("availability was not attached")
	}
	if item.Runtime != 139 {
		t.Errorf("runtime = %v", item.Runtime)
	}
	if len(item.Genres) != 1 || item.Genres[0].Name != "Драма" {
		t.Errorf("genres = %+v", item.Genres)
	}
}

func TestMediaRecommendationsAttachKnownAvailability(t *testing.T) {
	env := newEnv(t, handlers{
		tmdb: func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/recommendations") {
				io.WriteString(w, `{"results":[
					{"id":1,"title":"Есть у провайдера","release_date":"2020-01-01","vote_average":7.0,"poster_path":"/a.jpg","vote_count":100},
					{"id":2,"title":"Неизвестно","release_date":"2021-01-01","vote_average":6.0,"poster_path":"/b.jpg","vote_count":100}
				],"page":1,"total_pages":1,"total_results":2}`)
				return
			}
			http.Error(w, "unexpected", http.StatusNotFound)
		},
	})

	tmdbID := 1.0
	if err := env.store.SaveSearchDocs(context.Background(), []store.SearchDoc{{
		Key:       "kp_1",
		TMDBID:    &tmdbID,
		Kind:      "movie",
		Title:     "есть у провайдера",
		Terms:     []string{"есть"},
		Available: true,
		Payload:   []byte(`{}`),
	}}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	response := env.serve(t, "/api/v1/media/movie/550/recommendations")
	if response.status != http.StatusOK {
		t.Fatalf("status = %d (%s)", response.status, response.body.Error)
	}

	list := decodeData[struct {
		Items []struct {
			TMDBID     float64 `json:"tmdbId"`
			Available  *bool   `json:"available"`
			CatalogKey *string `json:"catalogKey"`
		} `json:"items"`
		TotalResults int `json:"totalResults"`
	}](t, response.body.Data)

	if len(list.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(list.Items))
	}
	if list.Items[0].TMDBID != 1 || list.Items[0].Available == nil || !*list.Items[0].Available {
		t.Errorf("first item = %+v, want known available", list.Items[0])
	}
	if list.Items[0].CatalogKey == nil || *list.Items[0].CatalogKey != "kp_1" {
		t.Errorf("catalog key = %v", list.Items[0].CatalogKey)
	}
	if list.Items[1].Available != nil {
		t.Errorf("unknown item must stay null, got %v", *list.Items[1].Available)
	}
}

func TestMediaSeasonAndEpisode(t *testing.T) {
	env := newEnv(t, handlers{
		tmdb: func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/season/1") {
				io.WriteString(w, `{"season_number":1,"name":"Сезон 1","episodes":[
					{"episode_number":1,"name":"Пилот","air_date":"2011-04-17","still_path":"/s1.jpg","vote_average":8.0},
					{"episode_number":2,"name":"Второй","air_date":"2011-04-24","still_path":"/s2.jpg","vote_average":7.5}
				]}`)
				return
			}
			if strings.HasSuffix(r.URL.Path, "/episode/2") {
				io.WriteString(w, `{"episode_number":2,"name":"Второй","air_date":"2011-04-24","still_path":"/s2.jpg","runtime":55}`)
				return
			}
			http.Error(w, "unexpected", http.StatusNotFound)
		},
	})

	season := decodeData[struct {
		SeasonNumber int `json:"seasonNumber"`
		Episodes     []struct {
			EpisodeNumber int    `json:"episodeNumber"`
			Still         string `json:"still"`
		} `json:"episodes"`
	}](t, env.serve(t, "/api/v1/media/tv/1399/season/1").body.Data)
	if season.SeasonNumber != 1 || len(season.Episodes) != 2 {
		t.Fatalf("season = %+v", season)
	}
	if !strings.Contains(season.Episodes[0].Still, "w300") {
		t.Errorf("still = %q", season.Episodes[0].Still)
	}

	episode := decodeData[struct {
		EpisodeNumber int      `json:"episodeNumber"`
		Runtime       *float64 `json:"runtime"`
	}](t, env.serve(t, "/api/v1/media/tv/1399/season/1/episode/2").body.Data)
	if episode.EpisodeNumber != 2 || episode.Runtime == nil || *episode.Runtime != 55 {
		t.Errorf("episode = %+v", episode)
	}
}

func TestCollectionsListAndPage(t *testing.T) {
	env := newEnv(t, handlers{
		kinopoisk: func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, `{"total":100,"totalPages":5,"items":[
				{"kinopoiskId":1,"nameRu":"Первый","year":2020,"type":"FILM","posterUrl":"https://p/1.jpg","ratingKinopoisk":7.5,"genres":[{"genre":"драма"}],"countries":[{"country":"США"}]},
				{"kinopoiskId":2,"nameRu":"Второй","year":2021,"type":"FILM","posterUrl":"https://p/2.jpg","ratingKinopoisk":7.0,"genres":[{"genre":"драма"}],"countries":[{"country":"США"}]},
				{"kinopoiskId":3,"nameRu":"Третий","year":2022,"type":"FILM","posterUrl":"https://p/3.jpg","ratingKinopoisk":6.5,"genres":[{"genre":"драма"}],"countries":[{"country":"США"}]}
			]}`)
		},
	})

	list := decodeData[[]struct {
		Slug   string   `json:"slug"`
		Covers []string `json:"covers"`
		Total  int      `json:"total"`
	}](t, env.serve(t, "/api/v1/collections").body.Data)
	if len(list) == 0 {
		t.Fatal("collections are empty")
	}
	if len(list[0].Covers) != 3 || list[0].Total != 100 {
		t.Errorf("first collection = %+v", list[0])
	}

	page := decodeData[struct {
		Collection struct {
			Slug string `json:"slug"`
		} `json:"collection"`
		Items []struct {
			KPID      float64 `json:"kpId"`
			Key       string  `json:"key"`
			Available *bool   `json:"available"`
		} `json:"items"`
		TotalPages int `json:"totalPages"`
	}](t, env.serve(t, "/api/v1/collections/top-250?page=2").body.Data)
	if page.Collection.Slug != "top-250" || len(page.Items) != 3 || page.TotalPages != 5 {
		t.Errorf("collection page = %+v", page)
	}
	if page.Items[0].Key != "kp_1" || page.Items[0].Available != nil {
		t.Errorf("first item = %+v", page.Items[0])
	}

	if response := env.serve(t, "/api/v1/collections/unknown"); response.status != http.StatusNotFound {
		t.Errorf("unknown collection status = %d, want 404", response.status)
	}
}

func TestAccountFlow(t *testing.T) {
	env := newEnv(t, handlers{})
	session, err := env.account.Authenticate(context.Background(), "code", "", "test")
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	token := session.AccessToken

	if response := env.serve(t, "/api/v1/auth/me"); response.status != http.StatusUnauthorized {
		t.Errorf("anonymous me = %d, want 401", response.status)
	}

	me := decodeData[struct {
		Username string `json:"username"`
		Email    string `json:"email"`
	}](t, env.request(t, http.MethodGet, "/api/v1/auth/me", token, nil).body.Data)
	if me.Username != "emilumiq" || me.Email != "emily@example.com" {
		t.Errorf("me = %+v", me)
	}

	patch := env.request(t, http.MethodPatch, "/api/v1/me", token, map[string]any{"displayName": "Emily W", "bio": "meow"})
	if patch.status != http.StatusOK {
		t.Fatalf("patch = %d (%s)", patch.status, patch.body.Error)
	}

	entry := env.request(t, http.MethodPut, "/api/v1/me/entries/kp_361", token, map[string]any{
		"kind": "movie", "status": "watching", "score": 9, "progress": 1, "title": "Бойцовский клуб", "genres": []string{"drama"},
	})
	if entry.status != http.StatusOK {
		t.Fatalf("entry = %d (%s)", entry.status, entry.body.Error)
	}

	entries := decodeData[[]struct {
		Key   string `json:"key"`
		Title string `json:"title"`
	}](t, env.request(t, http.MethodGet, "/api/v1/me/entries", token, nil).body.Data)
	if len(entries) != 1 || entries[0].Key != "kp_361" {
		t.Errorf("entries = %+v", entries)
	}

	post := env.request(t, http.MethodPost, "/api/v1/me/posts", token, map[string]any{
		"body": "Привет", "imageUrl": "https://img.example/p.jpg",
	})
	if post.status != http.StatusOK {
		t.Fatalf("post = %d (%s)", post.status, post.body.Error)
	}

	profile := decodeData[struct {
		User struct {
			Username    string `json:"username"`
			DisplayName string `json:"displayName"`
		} `json:"user"`
		Stats struct {
			Movie int `json:"movie"`
		} `json:"stats"`
		Entries []struct {
			Key string `json:"key"`
		} `json:"entries"`
	}](t, env.serve(t, "/api/v1/users/emilumiq").body.Data)
	if profile.User.Username != "emilumiq" || profile.User.DisplayName != "Emily W" {
		t.Errorf("profile user = %+v", profile.User)
	}
	if profile.Stats.Movie != 1 || len(profile.Entries) != 1 {
		t.Errorf("profile = %+v", profile)
	}

	activity := decodeData[[]struct {
		Type string `json:"type"`
	}](t, env.serve(t, "/api/v1/users/emilumiq/activity").body.Data)
	if len(activity) < 2 {
		t.Errorf("activity = %+v", activity)
	}
}

func TestAvatarUploadURL(t *testing.T) {
	env := newEnv(t, handlers{})
	session, err := env.account.Authenticate(context.Background(), "code", "", "test")
	if err != nil {
		t.Fatalf("auth: %v", err)
	}

	response := env.request(t, http.MethodPost, "/api/v1/me/avatar/upload-url", session.AccessToken, map[string]any{
		"contentType": "image/png",
	})
	if response.status != http.StatusOK {
		t.Fatalf("status = %d (%s)", response.status, response.body.Error)
	}

	data := decodeData[struct {
		UploadURL string `json:"uploadUrl"`
		PublicURL string `json:"publicUrl"`
		Key       string `json:"key"`
	}](t, response.body.Data)
	if !strings.Contains(data.UploadURL, "X-Amz-Signature") || !strings.Contains(data.UploadURL, "bucket") {
		t.Errorf("upload url = %q", data.UploadURL)
	}
	if !strings.HasPrefix(data.PublicURL, "https://cdn.example/avatars/") {
		t.Errorf("public url = %q", data.PublicURL)
	}
	if !strings.HasSuffix(data.Key, ".png") {
		t.Errorf("key = %q", data.Key)
	}

	bad := env.request(t, http.MethodPost, "/api/v1/me/avatar/upload-url", session.AccessToken, map[string]any{
		"contentType": "image/gif",
	})
	if bad.status != http.StatusBadRequest {
		t.Errorf("gif status = %d, want 400", bad.status)
	}

	anonymous := env.request(t, http.MethodPost, "/api/v1/me/avatar/upload-url", "", map[string]any{
		"contentType": "image/png",
	})
	if anonymous.status != http.StatusUnauthorized {
		t.Errorf("anonymous status = %d, want 401", anonymous.status)
	}
}

func TestProfileKeepsSingleAsset(t *testing.T) {
	env := newEnv(t, handlers{})
	session, err := env.account.Authenticate(context.Background(), "code", "", "test")
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	token := session.AccessToken
	userID := session.User.ID

	setAvatar := func(url string) apiResponse {
		return env.request(t, http.MethodPatch, "/api/v1/me", token, map[string]any{"avatarUrl": url})
	}

	if response := setAvatar("https://cdn.example/avatars/" + userID + "/old.png"); response.status != http.StatusOK {
		t.Fatalf("first avatar = %d (%s)", response.status, response.body.Error)
	}
	if len(*env.deleted) != 0 {
		t.Fatalf("nothing to delete yet, got %v", *env.deleted)
	}

	if response := setAvatar("https://cdn.example/avatars/" + userID + "/new.png"); response.status != http.StatusOK {
		t.Fatalf("second avatar = %d (%s)", response.status, response.body.Error)
	}
	if len(*env.deleted) != 1 || (*env.deleted)[0] != "avatars/"+userID+"/old.png" {
		t.Errorf("deleted = %v, want the old avatar", *env.deleted)
	}

	external := env.request(t, http.MethodPatch, "/api/v1/me", token, map[string]any{
		"avatarUrl": "https://other.example/avatar.png",
	})
	if external.status != http.StatusOK {
		t.Fatalf("external avatar = %d", external.status)
	}
	if len(*env.deleted) != 2 || (*env.deleted)[1] != "avatars/"+userID+"/new.png" {
		t.Errorf("deleted = %v, want the previous R2 avatar only", *env.deleted)
	}
}

func TestFavoritesFlow(t *testing.T) {
	env := newEnv(t, handlers{})
	session, err := env.account.Authenticate(context.Background(), "code", "", "test")
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	token := session.AccessToken

	add := env.request(t, http.MethodPut, "/api/v1/me/favorites/character/tmdb-person-1", token, map[string]any{
		"title": "Наруто", "subtitle": "Наруто",
	})
	if add.status != http.StatusOK {
		t.Fatalf("add favorite = %d (%s)", add.status, add.body.Error)
	}

	media := env.request(t, http.MethodPut, "/api/v1/me/favorites/media/kp_1", token, map[string]any{
		"title": "Фильм", "image": "https://img/1.jpg",
	})
	if media.status != http.StatusOK {
		t.Fatalf("add media favorite = %d (%s)", media.status, media.body.Error)
	}

	list := decodeData[[]struct {
		Type  string `json:"type"`
		Title string `json:"title"`
	}](t, env.request(t, http.MethodGet, "/api/v1/me/favorites?type=character", token, nil).body.Data)
	if len(list) != 1 || list[0].Title != "Наруто" {
		t.Errorf("characters = %+v", list)
	}

	public := decodeData[[]struct {
		Type string `json:"type"`
	}](t, env.serve(t, "/api/v1/users/emilumiq/favorites").body.Data)
	if len(public) != 2 {
		t.Errorf("public favorites = %+v", public)
	}

	if response := env.request(t, http.MethodDelete, "/api/v1/me/favorites/character/tmdb-person-1", token, nil); response.status != http.StatusOK {
		t.Errorf("delete = %d", response.status)
	}
	if response := env.request(t, http.MethodPut, "/api/v1/me/favorites/anime/x", token, map[string]any{"title": "x"}); response.status != http.StatusBadRequest {
		t.Errorf("bad type = %d, want 400", response.status)
	}
}

func TestGraphQLSearchReadsTheIndex(t *testing.T) {
	env := newEnv(t, handlers{})

	payload := `{"key":"kp_42","kind":"movie","title":"Индексный Фильм","year":2020,` +
		`"poster":"https://img.example/index.jpg","rating":7.5,"votes":900,"available":true}`
	if err := env.store.SaveSearchDocs(context.Background(), []store.SearchDoc{{
		Key:       "kp_42",
		Kind:      "movie",
		Title:     "индексный фильм",
		Terms:     []string{"индексный", "фильм"},
		Votes:     900,
		Available: true,
		Payload:   []byte(payload),
		UpdatedAt: "2026-11-06T00:00:00.000Z",
	}}); err != nil {
		t.Fatalf("seed docs: %v", err)
	}

	response := env.request(t, http.MethodPost, "/api/v1/graphql", "", map[string]any{
		"query": `{ search(q: "индексный") { totalResults items { key title available } } }`,
	})
	if response.status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", response.status, response.body.Error)
	}

	var result struct {
		Search struct {
			TotalResults int `json:"totalResults"`
			Items        []struct {
				Key       string `json:"key"`
				Title     string `json:"title"`
				Available bool   `json:"available"`
			} `json:"items"`
		} `json:"search"`
	}
	if err := json.Unmarshal(response.body.Data, &result); err != nil {
		t.Fatalf("decode graphql response: %v (data=%s)", err, response.body.Data)
	}
	if result.Search.TotalResults != 1 || len(result.Search.Items) != 1 {
		t.Fatalf("search = %+v", result.Search)
	}
	if result.Search.Items[0].Key != "kp_42" || !result.Search.Items[0].Available {
		t.Errorf("item = %+v", result.Search.Items[0])
	}
	if env.calls.tmdb.count()+env.calls.kodik.count()+env.calls.alloha.count() != 0 {
		t.Error("graphql search must not touch metadata or providers")
	}
}

func TestGraphQLRejectsGet(t *testing.T) {
	env := newEnv(t, handlers{})

	response := env.serve(t, "/api/v1/graphql")
	if response.status != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", response.status)
	}
}

func TestRootReturnsHealth(t *testing.T) {
	env := newEnv(t, handlers{})

	response := env.serve(t, "/")
	if response.status != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.status)
	}
	if response.cacheControl != "no-store" {
		t.Errorf("cache-control = %q, want no-store", response.cacheControl)
	}
	data := decodeData[struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}](t, response.body.Data)
	if data.Status != "ok" || data.Version == "" {
		t.Errorf("health = %+v", data)
	}
}
