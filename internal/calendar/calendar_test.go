package calendar

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"openruntimes/handler/internal/catalog"
	"openruntimes/handler/internal/provider/tmdb"
	"openruntimes/handler/internal/store"
)

type noopRepo struct{}

func (noopRepo) Verdict(context.Context, string) (store.Verdict, bool, error) {
	return store.Verdict{}, false, nil
}
func (noopRepo) SaveVerdicts(context.Context, []store.Verdict) error { return nil }
func (noopRepo) SearchDocs(context.Context, []string, string, string, int, int) ([]store.SearchHit, error) {
	return nil, nil
}
func (noopRepo) SaveSearchDocs(context.Context, []store.SearchDoc) error { return nil }
func (noopRepo) DocsByTMDB(_ context.Context, ids []float64) (map[float64]store.SearchHit, error) {
	hits := map[float64]store.SearchHit{}
	for _, id := range ids {
		switch id {
		case 9999:
			hits[id] = store.SearchHit{Key: "tmdb_9999", Available: true}
		case 8888:
			hits[id] = store.SearchHit{Key: "tmdb_8888", Available: true}
		}
	}
	return hits, nil
}
func (noopRepo) DocsByKeys(context.Context, []string) (map[string]store.SearchHit, error) {
	return map[string]store.SearchHit{}, nil
}

func TestAnimeCalendarWindow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `[
			{"next_episode":5,"next_episode_at":"2026-11-10T10:00:00Z","duration":24,
			 "status":"ongoing","episodes":12,"episodes_aired":4,
			 "anime":{"id":"50418","name":"Ninjala","russian":"Ниндзяла","image":{"original":"https://img/1.jpg"}}},
			{"next_episode":2,"next_episode_at":"2026-04-01T10:00:00Z","duration":24,
			 "anime":{"id":"1","name":"Old","russian":"Старое","image":{"original":"https://img/2.jpg"}}}
		]`)
	}))
	t.Cleanup(server.Close)

	catalogService := catalog.NewService(catalog.Providers{}, noopRepo{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	service := New(server.URL, tmdb.New("key", "", "http://127.0.0.1:1"), catalogService)

	from, to := "2026-11-01", "2026-11-30"
	result, err := service.Get(context.Background(), Query{Kind: "anime", From: &from, To: &to})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(result.Items) != 1 {
		t.Fatalf("items = %d, want 1 inside the window", len(result.Items))
	}

	item := result.Items[0]
	if item.Title != "Ниндзяла" || item.Episode == nil || *item.Episode != 5 {
		t.Errorf("item = %+v", item)
	}
	if item.CatalogKey == nil || *item.CatalogKey != "shikimori_50418" {
		t.Errorf("catalog key = %v", item.CatalogKey)
	}
	if result.Source != "kodik" || result.TotalResults != 1 {
		t.Errorf("result = %+v", result)
	}
}

func TestDoramaCalendarMixesPremieresAndEpisodes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/discover/tv" && r.URL.Query().Get("first_air_date.gte") != "":
			io.WriteString(w, `{"page":1,"total_pages":1,"total_results":1,"results":[
				{"id":9999,"name":"Новая дорама","original_name":"New Drama","first_air_date":"2026-11-05","poster_path":"/new.jpg"}]}`)
		case r.URL.Path == "/discover/tv" && r.URL.Query().Get("with_status") == "0" && r.URL.Query().Get("page") == "1":
			io.WriteString(w, `{"page":1,"total_pages":2,"total_results":1,"results":[
				{"id":8888,"name":"Идущая дорама","original_name":"Ongoing Drama","first_air_date":"2025-01-01","poster_path":"/ongoing.jpg","genre_ids":[18]}]}`)
		case r.URL.Path == "/discover/tv":
			io.WriteString(w, `{"page":2,"total_pages":2,"total_results":1,"results":[]}`)
		case r.URL.Path == "/tv/8888":
			io.WriteString(w, `{"next_episode_to_air":{"air_date":"2026-11-08","season_number":1,"episode_number":6}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	catalogService := catalog.NewService(catalog.Providers{}, noopRepo{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	service := New("", tmdb.New("key", "", server.URL), catalogService)

	from, to := "2026-11-01", "2026-11-30"
	result, err := service.Get(context.Background(), Query{Kind: "dorama", From: &from, To: &to})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if result.Source != "tmdb" || len(result.Items) != 2 {
		t.Fatalf("result = %+v", result)
	}

	first, second := result.Items[0], result.Items[1]
	if first.Kind != "dorama" || first.Event != "premiere" || first.Title != "Новая дорама" {
		t.Errorf("premiere = %+v", first)
	}
	if second.Event != "episode" || second.Episode == nil || *second.Episode != 6 || second.Season == nil || *second.Season != 1 {
		t.Errorf("episode = %+v", second)
	}
	if second.Country == nil || *second.Country != "KR" {
		t.Errorf("country = %v", second.Country)
	}
}
