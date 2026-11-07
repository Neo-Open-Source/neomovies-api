package catalog

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"openruntimes/handler/internal/provider/anilist"
	"openruntimes/handler/internal/provider/kodik"
	"openruntimes/handler/internal/store"
)

type capturingRepository struct {
	noopRepository
	docs []store.SearchDoc
}

func (r *capturingRepository) SaveSearchDocs(_ context.Context, docs []store.SearchDoc) error {
	r.docs = append(r.docs, docs...)
	return nil
}

func aniListRankingServer(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{"Page": map[string]any{"media": []map[string]any{
				{
					"id":           101573,
					"idMal":        37786,
					"title":        map[string]any{"romaji": "Yagate Kimi ni Naru", "english": "Bloom Into You", "native": ""},
					"startDate":    map[string]any{"year": 2018},
					"averageScore": 78,
					"popularity":   140070,
					"coverImage":   map[string]any{"large": "https://img.example/bloom.jpg"},
					"genres":       []string{"Romance"},
				},
				{
					"id":           999,
					"idMal":        0,
					"title":        map[string]any{"romaji": "Hidden Only", "english": "", "native": ""},
					"startDate":    map[string]any{"year": 2020},
					"averageScore": 70,
					"popularity":   1000,
					"coverImage":   map[string]any{"large": "https://img.example/hidden.jpg"},
					"genres":       []string{"Drama"},
				},
			}}},
		})
	}))
	t.Cleanup(server.Close)
	return server
}

func TestIndexAniListAddsHiddenTitlesToSearch(t *testing.T) {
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

	repo := &capturingRepository{}
	service := NewService(Providers{
		AniList: anilist.New(aniListRankingServer(t).URL),
		Kodik:   kodik.New("token", kodikServer.URL),
	}, repo, slog.New(slog.NewTextHandler(io.Discard, nil)))

	saved, err := service.IndexAniList(context.Background(), ListPopular, 1, 50)
	if err != nil {
		t.Fatalf("index anilist: %v", err)
	}
	if saved != 2 || len(repo.docs) != 2 {
		t.Fatalf("docs = %d (saved %d), want 2", len(repo.docs), saved)
	}

	byKey := map[string]store.SearchDoc{}
	for _, doc := range repo.docs {
		byKey[doc.Key] = doc
	}

	playable, ok := byKey["shikimori_37786"]
	if !ok || !playable.Available {
		t.Fatalf("missing playable shikimori_37786 doc: %+v", repo.docs)
	}
	if !hasTerm(playable.Terms, "bloom") {
		t.Errorf("doc terms = %v, want the AniList english title indexed", playable.Terms)
	}

	hidden, ok := byKey["anilist_999"]
	if !ok || hidden.Available {
		t.Fatalf("missing unavailable anilist_999 doc: %+v", repo.docs)
	}
}

func hasTerm(terms []string, want string) bool {
	for _, term := range terms {
		if term == want {
			return true
		}
	}
	return false
}
