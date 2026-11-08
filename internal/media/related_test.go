package media

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"openruntimes/handler/internal/provider/tmdb"
)

func relatedTMDB(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/movie/603":
			json.NewEncoder(w).Encode(map[string]any{
				"id": 603, "title": "Матрица",
				"production_companies": []map[string]any{{"id": 420, "name": "Marvel Studios"}},
			})
		case "/discover/movie":
			json.NewEncoder(w).Encode(map[string]any{
				"page": 1, "total_pages": 1, "total_results": 2,
				"results": []map[string]any{
					{"id": 603, "title": "Матрица", "release_date": "1999-03-30", "popularity": 30, "poster_path": "/a.jpg", "vote_count": 100},
					{"id": 100, "title": "Другой фильм", "release_date": "2001-01-01", "popularity": 20, "poster_path": "/b.jpg", "vote_count": 50},
				},
			})
		case "/movie/603/credits":
			json.NewEncoder(w).Encode(map[string]any{
				"cast": []map[string]any{{"id": 1, "name": "A"}, {"id": 2, "name": "B"}},
				"crew": []map[string]any{{"id": 3, "name": "C", "job": "Director"}},
			})
		case "/person/1":
			personCredits(w, []map[string]any{{"id": 100, "title": "Общий", "media_type": "movie", "popularity": 20}, {"id": 101, "title": "Редкий", "media_type": "movie", "popularity": 5}})
		case "/person/2":
			personCredits(w, []map[string]any{{"id": 100, "title": "Общий", "media_type": "movie", "popularity": 20}, {"id": 102, "title": "Второй", "media_type": "movie", "popularity": 8}})
		case "/person/3":
			personCredits(w, []map[string]any{{"id": 100, "title": "Общий", "media_type": "movie", "popularity": 20}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func personCredits(w http.ResponseWriter, cast []map[string]any) {
	json.NewEncoder(w).Encode(map[string]any{
		"id": 1, "name": "X",
		"combined_credits": map[string]any{"cast": cast},
	})
}

func TestRelatedByStudioExcludesSource(t *testing.T) {
	service := New(tmdb.New("key", "", relatedTMDB(t).URL), nil, nil, nil)

	list, err := service.RelatedByStudio(context.Background(), "movie", 603, 1, false)
	if err != nil {
		t.Fatalf("related studio: %v", err)
	}
	if len(list.Items) != 1 || list.Items[0].TMDBID != 100 {
		t.Fatalf("items = %+v", list.Items)
	}
	if list.Label == nil || *list.Label != "Marvel Studios" {
		t.Errorf("label = %v", list.Label)
	}
}

func TestRelatedByCastRanksSharedCredits(t *testing.T) {
	service := New(tmdb.New("key", "", relatedTMDB(t).URL), nil, nil, nil)

	list, err := service.RelatedByCast(context.Background(), "movie", 603, 1, false)
	if err != nil {
		t.Fatalf("related cast: %v", err)
	}
	if list.TotalResults != 3 || len(list.Items) != 3 {
		t.Fatalf("list = %+v", list)
	}
	if list.Items[0].TMDBID != 100 {
		t.Errorf("first = %+v, want the title shared by all three people", list.Items[0])
	}
}
