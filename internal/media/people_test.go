package media

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"openruntimes/handler/internal/provider/tmdb"
)

func personTMDB(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/person/31" {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"id":                   31,
			"name":                 "Том Хэнкс",
			"profile_path":         "/hanks.jpg",
			"known_for_department": "Acting",
			"combined_credits": map[string]any{
				"cast": []map[string]any{
					{"id": 13, "media_type": "movie", "title": "Форрест Гамп", "original_title": "Forrest Gump", "release_date": "1994-06-23", "popularity": 10.0, "character": "Forrest"},
					{"id": 1668, "media_type": "tv", "name": "Друзья", "original_name": "Friends", "first_air_date": "1994-09-22", "popularity": 50.0, "character": "Himself"},
				},
				"crew": []map[string]any{
					{"id": 13, "media_type": "movie", "title": "Форрест Гамп", "original_title": "Forrest Gump", "release_date": "1994-06-23", "popularity": 10.0, "job": "Director"},
				},
			},
		})
	}))
	t.Cleanup(server.Close)
	return server
}

func TestPersonReturnsProfile(t *testing.T) {
	service := New(tmdb.New("key", "", personTMDB(t).URL), nil, nil, nil)

	person, err := service.Person(context.Background(), 31)
	if err != nil {
		t.Fatalf("person: %v", err)
	}
	if person.Name != "Том Хэнкс" || person.Department != "Acting" {
		t.Errorf("person = %+v", person)
	}
	if person.Profile == nil || len(person.Profiles) != 3 {
		t.Errorf("profiles = %+v", person.Profiles)
	}
}

func TestPersonCreditsDedupesAndPaginates(t *testing.T) {
	service := New(tmdb.New("key", "", personTMDB(t).URL), nil, nil, nil)

	first, err := service.PersonCredits(context.Background(), 31, 1, 1)
	if err != nil {
		t.Fatalf("credits: %v", err)
	}
	if first.TotalResults != 2 || first.TotalPages != 2 {
		t.Fatalf("pagination = %d/%d, want 2/2", first.TotalResults, first.TotalPages)
	}
	if len(first.Items) != 1 || first.Items[0].Title != "Друзья" || first.Items[0].MediaType != "tv" {
		t.Fatalf("first page = %+v", first.Items)
	}

	second, err := service.PersonCredits(context.Background(), 31, 2, 1)
	if err != nil {
		t.Fatalf("credits page 2: %v", err)
	}
	if len(second.Items) != 1 || second.Items[0].Title != "Форрест Гамп" {
		t.Fatalf("second page = %+v", second.Items)
	}
	if second.Items[0].CreditType != "cast" || second.Items[0].Role == nil || *second.Items[0].Role != "Forrest" {
		t.Errorf("crew credit must merge into the cast credit: %+v", second.Items[0])
	}
}
