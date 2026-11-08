package catalog

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"openruntimes/handler/internal/platform/jsonx"
	"openruntimes/handler/internal/provider/alloha"
	"openruntimes/handler/internal/provider/kodik"
	"openruntimes/handler/internal/provider/tmdb"
	"openruntimes/handler/internal/store"
)

type noopRepository struct{}

func (noopRepository) Verdict(context.Context, string) (store.Verdict, bool, error) {
	return store.Verdict{}, false, nil
}

func (noopRepository) SaveVerdicts(context.Context, []store.Verdict) error { return nil }

func (noopRepository) SearchDocs(context.Context, []string, string, string, int, int) ([]store.SearchHit, error) {
	return nil, nil
}

func (noopRepository) SaveSearchDocs(context.Context, []store.SearchDoc) error { return nil }

func (noopRepository) DocsByTMDB(context.Context, []float64) (map[float64]store.SearchHit, error) {
	return map[float64]store.SearchHit{}, nil
}

func (noopRepository) DocsByKeys(context.Context, []string) (map[string]store.SearchHit, error) {
	return map[string]store.SearchHit{}, nil
}

func TestAvailabilityKeySeparatesMovieAndTVWithSameTMDBID(t *testing.T) {
	movie := candidate{Kind: KindMovie, TMDBID: jsonx.Ptr(873.0)}
	tv := candidate{Kind: KindTV, TMDBID: jsonx.Ptr(873.0)}
	if availabilityKey(movie) == availabilityKey(tv) {
		t.Fatalf("movie and tv share availability key %q", availabilityKey(movie))
	}
}

func TestAllohaIsCheckedWhenKodikMissesAnime(t *testing.T) {
	kodikServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"results":[]}`)
	}))
	t.Cleanup(kodikServer.Close)

	tmdbServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"results":[{"id":555,"media_type":"tv","name":"Аниме","first_air_date":"2018-01-01"}]}`)
	}))
	t.Cleanup(tmdbServer.Close)

	allohaServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("tmdb") != "555" {
			t.Errorf("alloha tmdb = %q, want 555", r.URL.Query().Get("tmdb"))
			http.Error(w, "unexpected", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"status":"success","data":{"name":"Аниме","year":"2018","category_id":"3",
			"poster":"https://img.example/anime.jpg","rating_kp":"7.0","id_kp":"555","id_tmdb":"555","token_movie":"tok"}}`)
	}))
	t.Cleanup(allohaServer.Close)

	service := NewService(Providers{
		Alloha: alloha.New("token", allohaServer.URL),
		Kodik:  kodik.New("token", kodikServer.URL),
		TMDB:   tmdb.New("key", "", tmdbServer.URL),
	}, noopRepository{}, slog.New(slog.NewTextHandler(io.Discard, nil)))

	item := candidate{
		ShikimoriID:   jsonx.Ptr(777.0),
		Kind:          KindAnime,
		Title:         "Аниме",
		TitleOriginal: text("Anime"),
		Year:          jsonx.Ptr(2018),
	}

	payloads, err := service.resolveByShikimori(context.Background(), item)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if len(payloads) != 1 || payloads[0].Alloha == nil {
		t.Fatalf("payloads = %+v, want the alloha fallback", payloads)
	}
	if payloads[0].Key != "kp_555" {
		t.Errorf("key = %q, want kp_555", payloads[0].Key)
	}
}

func TestAnimeFallsBackToKodikByMalID(t *testing.T) {
	kodikServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("shikimori_id") != "37786" {
			io.WriteString(w, `{"results":[]}`)
			return
		}
		io.WriteString(w, `{"results":[{"id":"k-37786","title":"В конечном счете я стану твоей",
			"title_orig":"Yagate Kimi ni Naru","type":"anime-serial","year":2018,
			"shikimori_id":"37786","kinopoisk_id":"1048734","imdb_id":"tt8470466",
			"link":"//kodik.example/serial/1",
			"material_data":{"poster_url":"https://img/p.jpg","kinopoisk_rating":7.8,"all_genres":["Романтика"],"countries":["Япония"]}}]}`)
	}))
	t.Cleanup(kodikServer.Close)

	service := NewService(Providers{
		Kodik: kodik.New("token", kodikServer.URL),
	}, noopRepository{}, slog.New(slog.NewTextHandler(io.Discard, nil)))

	item := candidate{
		Kind:          KindAnime,
		Title:         "Bloom into you",
		TitleOriginal: text("Yagate Kimi ni Naru"),
		MALID:         jsonx.Ptr(37786.0),
		Year:          jsonx.Ptr(2018),
		Aliases:       []string{"Bloom into you", "Yagate Kimi ni Naru"},
	}

	payloads, err := service.resolveAnimeByTitle(context.Background(), item)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if len(payloads) == 0 || payloads[0].Kodik == nil {
		t.Fatalf("payloads = %+v, want kodik payload", payloads)
	}
	if payloads[0].Key != "shikimori_37786" {
		t.Errorf("key = %q, want shikimori_37786", payloads[0].Key)
	}
}

func TestKodikPayloadPicksMatchingMovie(t *testing.T) {
	kodikServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("shikimori_id") == "11977" {
			io.WriteString(w, `{"results":[
				{"id":"movie-2","title":"Волшебница Мадока Магика 2","title_orig":"Gekijou-ban Mahou Shoujo Madoka Magica: Kouhen Eien no monogatari","type":"anime","year":2012,"shikimori_id":"11977","kinopoisk_id":"687442","link":"//kodik/2","material_data":{"poster_url":"https://img/2.jpg"}},
				{"id":"movie-1","title":"Волшебница Мадока Магика: Начало истории","title_orig":"Gekijou-ban Mahou Shoujo Madoka Magica: Zenpen Hajimari no monogatari","type":"anime","year":2012,"shikimori_id":"11977","kinopoisk_id":"687440","link":"//kodik/1","material_data":{"poster_url":"https://img/1.jpg"}}
			]}`)
			return
		}
		io.WriteString(w, `{"results":[]}`)
	}))
	t.Cleanup(kodikServer.Close)

	service := NewService(Providers{
		Kodik: kodik.New("token", kodikServer.URL),
	}, noopRepository{}, slog.New(slog.NewTextHandler(io.Discard, nil)))

	item := candidate{
		Kind:          KindAnime,
		ShikimoriID:   jsonx.Ptr(11977.0),
		Title:         "Девочка-волшебница Мадока★Волшебный фильм 1: История начала",
		TitleOriginal: text("Mahou Shoujo Madoka★Magica Movie 1: Hajimari no Monogatari"),
		Year:          jsonx.Ptr(2012),
		Aliases:       []string{"Mahou Shoujo Madoka★Magica Movie 1: Hajimari no Monogatari"},
	}

	payload, err := service.kodikPayload(context.Background(), item)
	if err != nil {
		t.Fatalf("payload: %v", err)
	}
	if payload == nil || payload.Kodik == nil || payload.Kodik.ID != "movie-1" {
		t.Fatalf("payload = %+v, want movie-1", payload)
	}
	if payload.Kodik.KPID == nil || *payload.Kodik.KPID != 687440 {
		t.Errorf("kp = %v, want 687440", payload.Kodik.KPID)
	}
}
