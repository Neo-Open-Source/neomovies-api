package store

import (
	"context"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()

	path := filepath.Join(t.TempDir(), "neowatch.db")
	db, err := Open(context.Background(), "file:"+path, "")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	return db
}

func TestSaveAndReadPage(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	pages := []Page{
		{ID: "movie:popular:1", Payload: []byte(`{"items":[]}`), GeneratedAt: "2026-11-06T00:00:00.000Z"},
		{ID: "movie:popular:2", Payload: []byte(`{"items":[]}`), GeneratedAt: "2026-11-06T00:00:00.000Z"},
	}
	if err := store.SavePages(ctx, pages); err != nil {
		t.Fatalf("save pages: %v", err)
	}

	page, ok, err := store.Page(ctx, "movie:popular:2")
	if err != nil || !ok {
		t.Fatalf("read page: ok=%v err=%v", ok, err)
	}
	if string(page.Payload) != `{"items":[]}` {
		t.Errorf("payload = %s", page.Payload)
	}
}

func TestSavePagesOverwritesExisting(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.SavePages(ctx, []Page{{ID: "movie:top:1", Payload: []byte(`{"v":1}`)}}); err != nil {
		t.Fatalf("save: %v", err)
	}
	if err := store.SavePages(ctx, []Page{{ID: "movie:top:1", Payload: []byte(`{"v":2}`)}}); err != nil {
		t.Fatalf("save: %v", err)
	}

	page, _, err := store.Page(ctx, "movie:top:1")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(page.Payload) != `{"v":2}` {
		t.Errorf("payload = %s, want the second write", page.Payload)
	}
}

func TestMissingPageIsNotAnError(t *testing.T) {
	store := openTestStore(t)

	page, ok, err := store.Page(context.Background(), "tv:popular:99")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if ok || page.ID != "" {
		t.Errorf("page = %+v, ok = %v, want zero and false", page, ok)
	}
}

func TestDeletePagesByPrefix(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	pages := []Page{
		{ID: "anime:top:1", Payload: []byte(`{}`)},
		{ID: "anime:top:2", Payload: []byte(`{}`)},
		{ID: "anime:popular:1", Payload: []byte(`{}`)},
	}
	if err := store.SavePages(ctx, pages); err != nil {
		t.Fatalf("save: %v", err)
	}
	if err := store.DeletePages(ctx, "anime:top:"); err != nil {
		t.Fatalf("delete: %v", err)
	}

	for _, id := range []string{"anime:top:1", "anime:top:2"} {
		if _, ok, _ := store.Page(ctx, id); ok {
			t.Errorf("%s survived delete", id)
		}
	}
	if _, ok, _ := store.Page(ctx, "anime:popular:1"); !ok {
		t.Error("unrelated page was deleted")
	}
}

func TestVerdictRoundTrip(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	verdicts := []Verdict{
		{Key: "kp:500", Status: "found", Payload: []byte(`[{"Provider":"alloha"}]`), CheckedAt: "2026-11-06T00:00:00.000Z"},
		{Key: "kp:501", Status: "missing", Payload: []byte(`[]`), CheckedAt: "2026-11-06T00:00:00.000Z"},
	}
	if err := store.SaveVerdicts(ctx, verdicts); err != nil {
		t.Fatalf("save verdicts: %v", err)
	}

	found, ok, err := store.Verdict(ctx, "kp:500")
	if err != nil || !ok {
		t.Fatalf("read verdict: ok=%v err=%v", ok, err)
	}
	if found.Status != "found" || string(found.Payload) != `[{"Provider":"alloha"}]` {
		t.Errorf("verdict = %+v", found)
	}

	if err := store.SaveVerdicts(ctx, []Verdict{{Key: "kp:500", Status: "missing", Payload: []byte(`[]`), CheckedAt: "2026-11-07T00:00:00.000Z"}}); err != nil {
		t.Fatalf("overwrite: %v", err)
	}
	updated, _, _ := store.Verdict(ctx, "kp:500")
	if updated.Status != "missing" {
		t.Errorf("status = %q, want missing after overwrite", updated.Status)
	}
}

func TestSearchDocsMatchesAllTokens(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	docs := []SearchDoc{
		{Key: "kp_1", Kind: "movie", Title: "властелин колец", Terms: []string{"властелин", "колец"}, Votes: 100, Payload: []byte(`{"key":"kp_1"}`)},
		{Key: "kp_2", Kind: "movie", Title: "властелин", Terms: []string{"властелин"}, Votes: 900, Payload: []byte(`{"key":"kp_2"}`)},
		{Key: "shikimori_3", Kind: "anime", Title: "властелин колец аниме", Terms: []string{"властелин", "колец", "аниме"}, Votes: 50, Payload: []byte(`{"key":"shikimori_3"}`)},
	}
	if err := store.SaveSearchDocs(ctx, docs); err != nil {
		t.Fatalf("save docs: %v", err)
	}

	hits, err := store.SearchDocs(ctx, []string{"властелин", "колец"}, "", "", 10, 0)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(hits) != 2 {
		t.Fatalf("hits = %d, want 2", len(hits))
	}
	if hits[0].Key != "kp_1" {
		t.Errorf("first hit = %s, want kp_1 (higher votes)", hits[0].Key)
	}

	filtered, err := store.SearchDocs(ctx, []string{"властелин", "колец"}, "", "anime", 10, 0)
	if err != nil || len(filtered) != 1 || filtered[0].Key != "shikimori_3" {
		t.Errorf("kind filter = %+v, err = %v", filtered, err)
	}
}

func TestSearchDocsDropsSingleTokenNoise(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.SaveSearchDocs(ctx, []SearchDoc{
		{Key: "kp_1", Kind: "movie", Title: "хоббит", Terms: []string{"хоббит"}, Votes: 10, Payload: []byte(`{}`)},
	}); err != nil {
		t.Fatalf("save: %v", err)
	}

	hits, err := store.SearchDocs(ctx, []string{"хоббит", "нежданное"}, "", "", 10, 0)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(hits) != 0 {
		t.Errorf("hits = %d, want a two-token query to require two matches", len(hits))
	}
}

func TestSearchDocsPrefixMatchesLastToken(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.SaveSearchDocs(ctx, []SearchDoc{
		{Key: "kp_7", Kind: "movie", Title: "терминатор", Terms: []string{"терминатор"}, Votes: 10, Payload: []byte(`{}`)},
	}); err != nil {
		t.Fatalf("save: %v", err)
	}

	hits, err := store.SearchDocs(ctx, []string{"терм"}, "", "", 10, 0)
	if err != nil || len(hits) != 1 {
		t.Fatalf("prefix search: hits=%d err=%v", len(hits), err)
	}
}

func TestSaveSearchDocsReplacesTerms(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.SaveSearchDocs(ctx, []SearchDoc{
		{Key: "kp_1", Kind: "movie", Title: "старое имя", Terms: []string{"старое", "имя"}, Payload: []byte(`{}`)},
	}); err != nil {
		t.Fatalf("save: %v", err)
	}
	if err := store.SaveSearchDocs(ctx, []SearchDoc{
		{Key: "kp_1", Kind: "movie", Title: "новое имя", Terms: []string{"новое", "имя"}, Payload: []byte(`{}`)},
	}); err != nil {
		t.Fatalf("save: %v", err)
	}

	if hits, _ := store.SearchDocs(ctx, []string{"старое"}, "", "", 10, 0); len(hits) != 0 {
		t.Errorf("stale term still matches: %+v", hits)
	}
	if hits, _ := store.SearchDocs(ctx, []string{"новое"}, "", "", 10, 0); len(hits) != 1 {
		t.Errorf("new term does not match: %+v", hits)
	}
}

func TestDocsByTMDB(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	one, two := 1.0, 2.0
	if err := store.SaveSearchDocs(ctx, []SearchDoc{
		{Key: "kp_1", TMDBID: &one, Kind: "movie", Title: "первый", Terms: []string{"первый"}, Available: true, Payload: []byte(`{}`)},
		{Key: "kp_2", TMDBID: &two, Kind: "movie", Title: "второй", Terms: []string{"второй"}, Available: false, Payload: []byte(`{}`)},
	}); err != nil {
		t.Fatalf("save: %v", err)
	}

	hits, err := store.DocsByTMDB(ctx, []float64{1, 2, 3})
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if len(hits) != 2 {
		t.Fatalf("hits = %d, want 2", len(hits))
	}
	if hits[1].Key != "kp_1" || !hits[1].Available {
		t.Errorf("hit 1 = %+v", hits[1])
	}
	if hits[2].Key != "kp_2" || hits[2].Available {
		t.Errorf("hit 2 = %+v", hits[2])
	}
}

func TestSearchDocsMatchesPhraseInAliases(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.SaveSearchDocs(ctx, []SearchDoc{{
		Key: "shikimori_37786", TMDBID: nil, Kind: "anime",
		Title: "в конечном счете я стану твоей",
		Terms: []string{"конечном", "счете", "стану", "твоей", "yagate", "kimi", "ni", "naru", "bloom", "into", "you"},
		Votes: 100, Available: true, Payload: []byte(`{"poster":"https://img/p.jpg"}`),
	}}); err != nil {
		t.Fatalf("save: %v", err)
	}

	hits, err := store.SearchDocs(ctx, []string{"bloom", "into", "you"}, "bloom into you", "", 10, 0)
	if err != nil || len(hits) != 1 || hits[0].Key != "shikimori_37786" {
		t.Fatalf("hits = %+v err=%v", hits, err)
	}
}

func TestDeleteSearchDocsRemovesIndexRows(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.SaveSearchDocs(ctx, []SearchDoc{
		{Key: "kp_1", Kind: "movie", Title: "первый", Terms: []string{"первый"}, Payload: []byte(`{}`)},
		{Key: "kp_2", Kind: "movie", Title: "второй", Terms: []string{"второй"}, Payload: []byte(`{}`)},
	}); err != nil {
		t.Fatalf("save: %v", err)
	}

	if err := store.DeleteSearchDocs(ctx, []string{"kp_1"}); err != nil {
		t.Fatalf("delete: %v", err)
	}

	if hits, _ := store.SearchDocs(ctx, []string{"первый"}, "", "", 10, 0); len(hits) != 0 {
		t.Errorf("deleted doc still matches: %+v", hits)
	}
	if hits, _ := store.SearchDocs(ctx, []string{"второй"}, "", "", 10, 0); len(hits) != 1 {
		t.Errorf("kept doc does not match: %+v", hits)
	}
}

func TestSearchDocsStemsRussianInflections(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.SaveSearchDocs(ctx, []SearchDoc{{
		Key: "shikimori_1", Kind: "anime", Title: "фильм",
		Terms:   []string{"девочка", "волшебница", "история", "восстания"},
		Payload: []byte(`{}`),
	}}); err != nil {
		t.Fatalf("save: %v", err)
	}

	hits, err := store.SearchDocs(ctx, []string{"восстание"}, "", "", 10, 0)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("hits = %d, want 1 for the inflected form", len(hits))
	}
}

func TestSearchDocsMatchesCyrillicQueryToLatinTitle(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.SaveSearchDocs(ctx, []SearchDoc{{
		Key: "shikimori_38256", Kind: "anime", Title: "записи о магии",
		Terms:   []string{"magia", "record", "mahou", "shoujo", "madoka", "magica", "gaiden"},
		Payload: []byte(`{}`),
	}}); err != nil {
		t.Fatalf("save: %v", err)
	}

	hits, err := store.SearchDocs(ctx, []string{"мадока"}, "", "", 10, 0)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("hits = %d, want 1 via transliteration", len(hits))
	}
}
