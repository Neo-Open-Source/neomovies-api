package pages

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"

	_ "modernc.org/sqlite"

	"openruntimes/handler/internal/cache"
	"openruntimes/handler/internal/store"
)

type fakeRedis struct {
	mu     sync.Mutex
	values map[string]string
	gets   int
	sets   int
}

func newFakeRedis(t *testing.T) (*fakeRedis, *cache.Cache) {
	t.Helper()

	fake := &fakeRedis{values: map[string]string{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var args []string
		if err := json.Unmarshal(body, &args); err != nil || len(args) < 2 {
			http.Error(w, "bad command", http.StatusBadRequest)
			return
		}

		fake.mu.Lock()
		defer fake.mu.Unlock()

		switch args[0] {
		case "GET":
			fake.gets++
			if value, ok := fake.values[args[1]]; ok {
				json.NewEncoder(w).Encode(map[string]any{"result": value})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"result": nil})
		case "SET":
			fake.sets++
			fake.values[args[1]] = args[2]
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
	return fake, client
}

func newStore(t *testing.T) *store.Store {
	t.Helper()

	path := filepath.Join(t.TempDir(), "neowatch.db")
	db, err := store.Open(context.Background(), "file:"+path, "")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestGetReadsThroughCache(t *testing.T) {
	fake, cache := newFakeRedis(t)
	db := newStore(t)
	ctx := context.Background()

	if err := db.SavePages(ctx, []store.Page{{ID: "movie:popular:1", Payload: []byte(`{"items":[]}`)}}); err != nil {
		t.Fatalf("save: %v", err)
	}

	reader := NewReader(db, cache, slog.New(slog.NewTextHandler(io.Discard, nil)))

	first, ok, err := reader.Get(ctx, "movie:popular:1")
	if err != nil || !ok || string(first) != `{"items":[]}` {
		t.Fatalf("first read: ok=%v err=%v payload=%s", ok, err, first)
	}
	if fake.sets != 1 {
		t.Errorf("sets = %d, want 1 write-through", fake.sets)
	}

	second, ok, err := reader.Get(ctx, "movie:popular:1")
	if err != nil || !ok || string(second) != `{"items":[]}` {
		t.Fatalf("second read: ok=%v err=%v", ok, err)
	}
	if fake.gets != 1 {
		t.Errorf("gets = %d, want the process memory cache to answer", fake.gets)
	}

	fresh := NewReader(db, cache, slog.New(slog.NewTextHandler(io.Discard, nil)))
	third, ok, err := fresh.Get(ctx, "movie:popular:1")
	if err != nil || !ok || string(third) != `{"items":[]}` {
		t.Fatalf("third read: ok=%v err=%v", ok, err)
	}
	if fake.gets != 2 {
		t.Errorf("gets = %d, want 2 after a cold process", fake.gets)
	}
}

func TestGetFallsBackToStoreWhenCacheFails(t *testing.T) {
	db := newStore(t)
	ctx := context.Background()

	if err := db.SavePages(ctx, []store.Page{{ID: "tv:top:2", Payload: []byte(`{"items":[1]}`)}}); err != nil {
		t.Fatalf("save: %v", err)
	}

	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	t.Cleanup(broken.Close)

	cacheClient, err := cache.Open(broken.URL, "token")
	if err != nil {
		t.Fatalf("open cache: %v", err)
	}

	reader := NewReader(db, cacheClient, slog.New(slog.NewTextHandler(io.Discard, nil)))
	payload, ok, err := reader.Get(ctx, "tv:top:2")
	if err != nil || !ok || string(payload) != `{"items":[1]}` {
		t.Fatalf("read: ok=%v err=%v payload=%s", ok, err, payload)
	}
}

func TestMissingPage(t *testing.T) {
	_, cache := newFakeRedis(t)
	reader := NewReader(newStore(t), cache, slog.New(slog.NewTextHandler(io.Discard, nil)))

	if _, ok, err := reader.Get(context.Background(), "movie:popular:99"); ok || err != nil {
		t.Fatalf("ok=%v err=%v, want a clean miss", ok, err)
	}
}
