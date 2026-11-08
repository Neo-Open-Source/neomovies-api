package catalog

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"openruntimes/handler/internal/provider/alloha"
	"openruntimes/handler/internal/provider/tmdb"
)

func TestReleasedBy(t *testing.T) {
	past, future, anons := "2020-01-01", "2999-01-01", StatusAnons
	if !releasedBy(&past, nil) {
		t.Error("past date should be released")
	}
	if releasedBy(&future, nil) {
		t.Error("future date should not be released")
	}
	if releasedBy(&past, &anons) {
		t.Error("anons status should not be released")
	}
	if !releasedBy(nil, nil) {
		t.Error("unknown date should stay in the feed")
	}
}

func TestTVPopularUsesTrendingAndDropsNonScripted(t *testing.T) {
	paths := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		switch r.URL.Path {
		case "/trending/tv/week":
			io.WriteString(w, `{"results":[
				{"id":1,"media_type":"tv","name":"Сериал","first_air_date":"2025-01-01","vote_average":7.5,"vote_count":500,"poster_path":"/a.jpg","genre_ids":[18],"overview":"Описание"},
				{"id":2,"media_type":"tv","name":"Ток-шоу","first_air_date":"2025-01-01","vote_average":6.0,"vote_count":75,"poster_path":"/b.jpg","genre_ids":[10767],"overview":"Описание"},
				{"id":3,"media_type":"tv","name":"Будущий сериал","first_air_date":"2999-01-01","vote_average":8.0,"vote_count":500,"poster_path":"/c.jpg","genre_ids":[18],"overview":"Описание"}
			]}`)
		case "/tv/1/external_ids":
			io.WriteString(w, `{}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	allohaServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("tmdb") != "1" {
			http.Error(w, "unexpected", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"status":"success","data":{"name":"Сериал","year":"2025","category_id":"3",
			"poster":"https://img.example/a.jpg","rating_kp":"7.5","id_kp":"1","id_tmdb":"1","token_movie":"tok"}}`)
	}))
	t.Cleanup(allohaServer.Close)

	service := NewService(Providers{
		TMDB:   tmdb.New("key", "", server.URL),
		Alloha: alloha.New("token", allohaServer.URL),
	}, noopRepository{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	items, err := service.ListPage(context.Background(), KindTV, ListPopular, 1, 20)
	if err != nil {
		t.Fatalf("list page: %v", err)
	}
	if len(paths) == 0 || paths[0] != "/trending/tv/week" {
		t.Fatalf("paths = %v, want trending first", paths)
	}
	if len(items) != 1 || items[0].Title != "Сериал" {
		t.Fatalf("items = %+v, want only the scripted show", items)
	}
}
