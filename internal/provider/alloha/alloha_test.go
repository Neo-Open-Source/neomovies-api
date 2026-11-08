package alloha

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"openruntimes/handler/internal/platform/jsonx"
)

func TestDetailFallsBackWhenSelectorMisses(t *testing.T) {
	seen := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		switch {
		case query.Get("kp") != "":
			seen = append(seen, "kp")
			io.WriteString(w, `{"status":"error","error_info":"not movie"}`)
		case query.Get("imdb") != "":
			seen = append(seen, "imdb")
			io.WriteString(w, `{"status":"error","error_info":"not movie"}`)
		case query.Get("tmdb") != "":
			seen = append(seen, "tmdb")
			io.WriteString(w, `{"status":"success","data":{"name":"Компьютерщики","id_tmdb":"2490"}}`)
		default:
			http.Error(w, "unexpected selector", http.StatusBadRequest)
		}
	}))
	t.Cleanup(server.Close)

	item, err := New("token", server.URL).Detail(context.Background(), DetailParams{
		KPID:   jsonx.Ptr(386715.0),
		IMDBID: text("tt0487831"),
		TMDBID: jsonx.Ptr(2490.0),
	})
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	if item == nil || item.Name == nil || *item.Name != "Компьютерщики" {
		t.Fatalf("item = %+v, want the tmdb hit", item)
	}
	want := []string{"kp", "imdb", "tmdb"}
	if len(seen) != len(want) {
		t.Fatalf("selectors = %v, want %v", seen, want)
	}
	for index := range want {
		if seen[index] != want[index] {
			t.Errorf("selectors = %v, want %v", seen, want)
		}
	}
}

func text(value string) *string {
	return &value
}
