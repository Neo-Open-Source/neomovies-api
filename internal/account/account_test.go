package account

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"openruntimes/handler/internal/catalog"
	"openruntimes/handler/internal/config"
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
func (noopRepo) DocsByTMDB(context.Context, []float64) (map[float64]store.SearchHit, error) {
	return map[float64]store.SearchHit{}, nil
}
func (noopRepo) DocsByKeys(context.Context, []string) (map[string]store.SearchHit, error) {
	return map[string]store.SearchHit{}, nil
}

func newTestAccount(t *testing.T) *Service {
	t.Helper()

	neo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/oauth/token" {
			io.WriteString(w, `{"access_token":"neo-access"}`)
			return
		}
		io.WriteString(w, `{"data":{"id":"neo-1","email":"emily@example.com","displayName":"Emily","username":"emilumiq","avatar":"https://img.example/a.jpg"}}`)
	}))
	t.Cleanup(neo.Close)

	db, err := store.Open(context.Background(), "file:"+filepath.Join(t.TempDir(), "test.db"), "")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	catalogService := catalog.NewService(catalog.Providers{}, noopRepo{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return New(db, config.NeoID{
		URL:          neo.URL,
		ClientID:     "client",
		ClientSecret: "secret",
		RedirectURI:  "https://app.example/auth/callback",
	}, config.Auth{
		JWTSecret:  "test-secret-test-secret-test-secret",
		Issuer:     "neowatch",
		Audience:   "neowatch-api",
		AccessTTL:  15 * time.Minute,
		RefreshTTL: 24 * time.Hour,
	}, catalogService)
}

func TestAuthenticateCreatesLocalAccount(t *testing.T) {
	service := newTestAccount(t)
	ctx := context.Background()

	session, err := service.Authenticate(ctx, "code", "", "test-agent")
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if session.User.Username != "emilumiq" || session.User.Email != "emily@example.com" {
		t.Errorf("user = %+v", session.User)
	}
	if session.User.ID == "" || session.User.ID == "neo-1" {
		t.Errorf("account must have its own id, got %q", session.User.ID)
	}

	claims, err := service.ParseToken(session.AccessToken)
	if err != nil || claims.UserID != session.User.ID {
		t.Fatalf("parse token: %v claims=%+v", err, claims)
	}

	rotated, err := service.Refresh(ctx, session.RefreshToken, "test-agent")
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if rotated.RefreshToken == session.RefreshToken {
		t.Error("refresh token must rotate")
	}
	if _, err := service.Refresh(ctx, session.RefreshToken, "test-agent"); err == nil {
		t.Error("old refresh token must be rejected after rotation")
	}
}

func TestSecondLoginReusesAccount(t *testing.T) {
	service := newTestAccount(t)
	ctx := context.Background()

	first, err := service.Authenticate(ctx, "code", "", "")
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, err := service.Authenticate(ctx, "code", "", "")
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if first.User.ID != second.User.ID {
		t.Errorf("ids differ: %s vs %s", first.User.ID, second.User.ID)
	}
}

func TestEntriesFeedStatsAndProfile(t *testing.T) {
	service := newTestAccount(t)
	ctx := context.Background()

	session, err := service.Authenticate(ctx, "code", "", "")
	if err != nil {
		t.Fatalf("auth: %v", err)
	}

	score := 9.0
	progress := 12.0
	duration := 24.0
	if _, err := service.UpsertEntry(ctx, session.User.ID, "shikimori_20", EntryInput{
		Status: text("watching"), Score: &score, Progress: &progress, DurationMinutes: &duration,
		Title: text("Наруто"), Genres: []string{"action", "adventure"},
	}); err != nil {
		t.Fatalf("entry: %v", err)
	}
	if _, err := service.UpsertEntry(ctx, session.User.ID, "kp_361", EntryInput{
		Status: text("completed"), Score: &score, Title: text("Бойцовский клуб"), Genres: []string{"drama"},
	}); err != nil {
		t.Fatalf("entry: %v", err)
	}

	profile, err := service.Profile(ctx, "emilumiq", session.User.ID)
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	if len(profile.Entries) != 2 {
		t.Errorf("entries = %d, want 2", len(profile.Entries))
	}
	if profile.Stats.MeanScore != 9 {
		t.Errorf("mean score = %v", profile.Stats.MeanScore)
	}
	if profile.Stats.Episodes != 12 || profile.Stats.Days != 0.2 {
		t.Errorf("stats = %+v", profile.Stats)
	}
	if len(profile.Genres) == 0 || profile.Genres[0].Count != 1 {
		t.Errorf("genres = %+v", profile.Genres)
	}

	if err := service.DeleteEntry(ctx, session.User.ID, "kp_361"); err != nil {
		t.Fatalf("delete: %v", err)
	}
}

func TestPostsAndActivity(t *testing.T) {
	service := newTestAccount(t)
	ctx := context.Background()

	session, err := service.Authenticate(ctx, "code", "", "")
	if err != nil {
		t.Fatalf("auth: %v", err)
	}

	post, err := service.CreatePost(ctx, session.User.ID, "Привет", "https://img.example/p.jpg")
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	if post.ID == "" || post.ImageURL == "" {
		t.Errorf("post = %+v", post)
	}
	if _, err := service.CreatePost(ctx, session.User.ID, "", ""); err == nil {
		t.Error("empty post must be rejected")
	}
	if _, err := service.CreatePost(ctx, session.User.ID, "bad", "file:///etc/passwd"); err == nil {
		t.Error("non-http image must be rejected")
	}

	posts, err := service.Posts(ctx, "emilumiq", 1, 10)
	if err != nil || len(posts) != 1 {
		t.Fatalf("posts = %v err=%v", posts, err)
	}

	items, err := service.Activity(ctx, "emilumiq", "", 1, 10)
	if err != nil || len(items) == 0 {
		t.Fatalf("activity = %v err=%v", items, err)
	}
}

func text(value string) *string { return &value }

func TestFavoritesAndEntryFlag(t *testing.T) {
	service := newTestAccount(t)
	ctx := context.Background()

	session, err := service.Authenticate(ctx, "code", "", "")
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	userID := session.User.ID

	if err := service.AddFavorite(ctx, userID, FavoriteView{Type: "media", ID: "kp_1", Title: "Фильм", Image: "https://img/1.jpg"}); err != nil {
		t.Fatalf("media favorite: %v", err)
	}
	if err := service.AddFavorite(ctx, userID, FavoriteView{Type: "character", ID: "tmdb-person-1", Title: "Наруто", Subtitle: "Наруто"}); err != nil {
		t.Fatalf("character favorite: %v", err)
	}
	if err := service.AddFavorite(ctx, userID, FavoriteView{Type: "staff", ID: "tmdb-person-2", Title: "Хаяо Миядзаки", Subtitle: "Режиссёр"}); err != nil {
		t.Fatalf("staff favorite: %v", err)
	}

	if err := service.AddFavorite(ctx, userID, FavoriteView{Type: "anime", ID: "x", Title: "x"}); err == nil {
		t.Error("unknown type must be rejected")
	}
	if err := service.AddFavorite(ctx, userID, FavoriteView{Type: "media", ID: "x", Title: ""}); err == nil {
		t.Error("empty title must be rejected")
	}
	if err := service.AddFavorite(ctx, userID, FavoriteView{Type: "media", ID: "x", Title: "x", Image: "file:///etc/passwd"}); err == nil {
		t.Error("non-http image must be rejected")
	}

	characters, err := service.FavoritesByID(ctx, userID, "character")
	if err != nil || len(characters) != 1 || characters[0].Title != "Наруто" {
		t.Fatalf("characters = %v err=%v", characters, err)
	}
	all, err := service.FavoritesByID(ctx, userID, "")
	if err != nil || len(all) != 3 {
		t.Fatalf("all favorites = %d err=%v", len(all), err)
	}

	favorite := true
	if _, err := service.UpsertEntry(ctx, userID, "kp_1", EntryInput{
		Status: text("watching"), Title: text("Фильм"), Favorite: &favorite,
	}); err != nil {
		t.Fatalf("entry: %v", err)
	}

	profile, err := service.Profile(ctx, "emilumiq", userID)
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	if profile.Favorites.Media != 1 || profile.Favorites.Character != 1 || profile.Favorites.Staff != 1 {
		t.Errorf("favorite counts = %+v", profile.Favorites)
	}
	if len(profile.Entries) != 1 || !profile.Entries[0].Favorite {
		t.Errorf("entry favorite = %+v", profile.Entries)
	}

	notFavorite := false
	entry, err := service.UpsertEntry(ctx, userID, "kp_1", EntryInput{Favorite: &notFavorite})
	if err != nil || entry.Favorite {
		t.Fatalf("unfavorite entry = %+v err=%v", entry, err)
	}
	if media, _ := service.FavoritesByID(ctx, userID, "media"); len(media) != 0 {
		t.Errorf("media favorites = %+v, want empty", media)
	}
}
