package catalog

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"openruntimes/handler/internal/provider/shikimori"
	"openruntimes/handler/internal/provider/tmdb"
)

func discoverTMDB(t *testing.T, discoverQuery *map[string]string) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/genre/movie/list":
			json.NewEncoder(w).Encode(map[string]any{
				"genres": []map[string]any{{"id": 18, "name": "Драма"}, {"id": 16, "name": "Мультфильм"}},
			})
		case "/genre/tv/list":
			json.NewEncoder(w).Encode(map[string]any{
				"genres": []map[string]any{{"id": 18, "name": "Драма"}},
			})
		case "/search/company":
			json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]any{{"id": 420, "name": "Marvel Studios"}},
			})
		case "/search/keyword":
			json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]any{{"id": 9715, "name": "lgbt"}},
			})
		case "/discover/movie", "/discover/tv":
			values := r.URL.Query()
			*discoverQuery = map[string]string{
				"with_genres":    values.Get("with_genres"),
				"with_keywords":  values.Get("with_keywords"),
				"with_companies": values.Get("with_companies"),
				"sort_by":        values.Get("sort_by"),
			}
			name := "Матрица"
			if r.URL.Path == "/discover/tv" {
				name = "Сериал"
			}
			json.NewEncoder(w).Encode(map[string]any{
				"page":          1,
				"total_pages":   3,
				"total_results": 42,
				"results": []map[string]any{{
					"id":             603,
					"title":          name,
					"original_title": name,
					"release_date":   "1999-03-30",
					"vote_average":   8.2,
					"vote_count":     20000,
					"poster_path":    "/matrix.jpg",
				}},
			})
		case "/movie/603/external_ids":
			io.WriteString(w, `{}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func discoverService(t *testing.T) (*Service, *map[string]string) {
	t.Helper()
	query := map[string]string{}
	server := discoverTMDB(t, &query)
	return NewService(Providers{TMDB: tmdb.New("key", "", server.URL)}, noopRepository{}, slog.New(slog.NewTextHandler(io.Discard, nil))), &query
}

func TestDiscoverTranslatesGenreName(t *testing.T) {
	service, query := discoverService(t)

	result, err := service.Discover(context.Background(), DiscoverParams{
		Kind: KindMovie, List: ListPopular, Genre: "драма", Page: 1,
	})
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if (*query)["with_genres"] != "18" {
		t.Errorf("with_genres = %q, want 18", (*query)["with_genres"])
	}
	if (*query)["sort_by"] != "popularity.desc" {
		t.Errorf("sort_by = %q", (*query)["sort_by"])
	}
	if len(result.Items) != 1 || result.Items[0].Key != "tmdb_603" {
		t.Fatalf("items = %+v", result.Items)
	}
	if result.TotalPages != 3 || result.TotalResults != 42 {
		t.Errorf("pagination = %d/%d", result.TotalPages, result.TotalResults)
	}
}

func TestDiscoverTranslatesTagToKeyword(t *testing.T) {
	service, query := discoverService(t)

	if _, err := service.Discover(context.Background(), DiscoverParams{
		Kind: KindMovie, List: ListTop, Tag: "lgbt", Page: 1,
	}); err != nil {
		t.Fatalf("discover: %v", err)
	}
	if (*query)["with_keywords"] != "9715" {
		t.Errorf("with_keywords = %q, want 9715", (*query)["with_keywords"])
	}
	if (*query)["sort_by"] != "vote_average.desc" {
		t.Errorf("sort_by = %q", (*query)["sort_by"])
	}
}

func TestDiscoverUsesRequestedKind(t *testing.T) {
	service, _ := discoverService(t)

	for _, kind := range []Kind{KindTV, KindAnime, KindDorama} {
		result, err := service.Discover(context.Background(), DiscoverParams{
			Kind: kind, List: ListPopular, Page: 1,
		})
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if len(result.Items) != 1 || result.Items[0].Kind != kind {
			t.Errorf("%s items = %+v", kind, result.Items)
		}
	}
}

func TestDiscoverStudioUsesCompanyID(t *testing.T) {
	service, query := discoverService(t)

	if _, err := service.Discover(context.Background(), DiscoverParams{
		Kind: KindMovie, List: ListPopular, Studio: "Marvel Studios",
	}); err != nil {
		t.Fatalf("discover: %v", err)
	}
	if (*query)["with_companies"] != "420" {
		t.Errorf("with_companies = %q, want 420", (*query)["with_companies"])
	}
}

func TestMatchStudioPrefersExactName(t *testing.T) {
	studios := []shikimori.Studio{
		{ID: 1, Name: "Kyoto Animation", FilteredName: "Kyoto Animation", Real: true},
		{ID: 569, Name: "MAPPA", FilteredName: "MAPPA", Real: true},
	}

	if match := matchStudio(studios, "mappa"); match == nil || match.ID != 569 {
		t.Fatalf("match = %+v, want MAPPA", match)
	}
	if match := matchStudio(studios, "kyoto"); match == nil || match.ID != 1 {
		t.Fatalf("match = %+v, want Kyoto Animation", match)
	}
	if match := matchStudio(studios, "unknown"); match != nil {
		t.Fatalf("match = %+v, want nil", match)
	}
}

func TestCardGenreAndTagFilters(t *testing.T) {
	card := Card{Genres: []string{"Драма", "romance"}, Tags: []string{"BL", "school"}}

	if !card.HasGenre("драма") || !card.HasGenre("Romance") || card.HasGenre("ужасы") {
		t.Error("genre filter is wrong")
	}
	if !card.HasTag("bl") || card.HasTag("lgbt") {
		t.Error("tag filter is wrong")
	}
}
