package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"openruntimes/handler/internal/account"
)

const (
	accessCookie  = "neowatch_access"
	refreshCookie = "neowatch_refresh"
)

func (s *server) registerAccountRoutes(router chi.Router) {
	router.Get("/api/v1/auth/login", s.authLogin)
	router.Get("/api/v1/auth/callback", s.authCallback)
	router.Get("/api/v1/auth/mobile-callback", s.authMobileCallback)
	router.Post("/api/v1/auth/refresh", s.authRefresh)
	router.Post("/api/v1/auth/logout", s.authLogout)
	router.Get("/api/v1/auth/me", s.authMe)

	router.Patch("/api/v1/me", s.updateProfile)
	router.Get("/api/v1/me/entries", s.listEntries)
	router.Put("/api/v1/me/entries/{key}", s.upsertEntry)
	router.Delete("/api/v1/me/entries/{key}", s.deleteEntry)
	router.Post("/api/v1/me/posts", s.createPost)
	router.Delete("/api/v1/me/posts/{id}", s.deletePost)
	router.Get("/api/v1/me/favorites", s.listMyFavorites)
	router.Put("/api/v1/me/favorites/{type}/{id}", s.addFavorite)
	router.Delete("/api/v1/me/favorites/{type}/{id}", s.removeFavorite)
	router.Get("/api/v1/users/{username}/favorites", s.userFavorites)
	router.Post("/api/v1/me/avatar/upload-url", s.avatarUploadURL)
	router.Post("/api/v1/me/banner/upload-url", s.bannerUploadURL)

	router.Get("/api/v1/users/{username}", s.userProfile)
	router.Get("/api/v1/users/{username}/posts", s.userPosts)
	router.Get("/api/v1/users/{username}/activity", s.userActivity)
}

func (s *server) authLogin(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	target, err := s.account.LoginURL(
		query.Get("redirect_uri"),
		query.Get("state"),
		query.Get("code_challenge"),
		query.Get("code_challenge_method"),
	)
	if err != nil {
		s.failAccount(w, err)
		return
	}
	s.write(w, "no-store", map[string]any{"url": target})
}

func (s *server) authCallback(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	session, err := s.account.Authenticate(r.Context(), query.Get("code"), query.Get("redirect_uri"), r.UserAgent())
	if err != nil {
		s.failAccount(w, err)
		return
	}

	s.setSessionCookies(w, r, session)
	redirect := frontendURL(query.Get("redirect_uri"))
	http.Redirect(w, r, redirect, http.StatusFound)
}

func (s *server) authMobileCallback(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	session, err := s.account.Authenticate(r.Context(), query.Get("code"), query.Get("redirect_uri"), r.UserAgent())
	if err != nil {
		s.failAccount(w, err)
		return
	}
	s.setSessionCookies(w, r, session)
	s.write(w, "no-store", session)
}

func (s *server) authRefresh(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RefreshToken string `json:"refreshToken"`
	}
	_ = decodeJSON(r, &body)

	token := body.RefreshToken
	if token == "" {
		token = readCookie(r, refreshCookie)
	}

	session, err := s.account.Refresh(r.Context(), token, r.UserAgent())
	if err != nil {
		s.failAccount(w, err)
		return
	}
	s.setSessionCookies(w, r, session)
	s.write(w, "no-store", session)
}

func (s *server) authLogout(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RefreshToken string `json:"refreshToken"`
		All          bool   `json:"all"`
	}
	_ = decodeJSON(r, &body)

	if body.All {
		if userID, ok := s.requireUser(r); ok {
			_ = s.account.LogoutAll(r.Context(), userID)
		}
	} else {
		token := body.RefreshToken
		if token == "" {
			token = readCookie(r, refreshCookie)
		}
		_ = s.account.Logout(r.Context(), token)
	}

	s.clearSessionCookies(w, r)
	s.write(w, "no-store", map[string]any{"loggedOut": true})
}

func (s *server) authMe(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(r)
	if !ok {
		s.fail(w, appError{status: http.StatusUnauthorized, message: "Unauthorized"})
		return
	}

	user, err := s.account.UserByID(r.Context(), userID)
	if err != nil {
		s.failAccount(w, err)
		return
	}
	s.write(w, "no-store", user)
}

func (s *server) updateProfile(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(r)
	if !ok {
		s.fail(w, appError{status: http.StatusUnauthorized, message: "Unauthorized"})
		return
	}

	var patch account.ProfilePatch
	if err := decodeJSON(r, &patch); err != nil {
		s.fail(w, badRequest("Invalid request body"))
		return
	}

	previous, err := s.account.UserByID(r.Context(), userID)
	if err != nil {
		s.failAccount(w, err)
		return
	}

	user, err := s.account.UpdateProfile(r.Context(), userID, patch)
	if err != nil {
		s.failAccount(w, err)
		return
	}

	if user.Avatar != previous.Avatar {
		s.deleteAsset(r, "avatars", userID, previous.Avatar)
	}
	if user.Banner != previous.Banner {
		s.deleteAsset(r, "banners", userID, previous.Banner)
	}

	s.write(w, "no-store", user)
}

func (s *server) deleteAsset(r *http.Request, folder, userID, assetURL string) {
	if assetURL == "" || !s.storage.Enabled() {
		return
	}

	key, ok := s.storage.KeyFromURL(assetURL)
	if !ok || !strings.HasPrefix(key, folder+"/"+userID+"/") {
		return
	}
	if err := s.storage.Delete(r.Context(), key); err != nil {
		s.logger.Warn("asset delete failed", "key", key, "err", err.Error())
	}
}

func (s *server) listEntries(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(r)
	if !ok {
		s.fail(w, appError{status: http.StatusUnauthorized, message: "Unauthorized"})
		return
	}

	query := r.URL.Query()
	entries, err := s.account.Entries(r.Context(), userID, query.Get("status"), query.Get("kind"))
	if err != nil {
		s.failAccount(w, err)
		return
	}
	s.write(w, "no-store", entries)
}

func (s *server) upsertEntry(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(r)
	if !ok {
		s.fail(w, appError{status: http.StatusUnauthorized, message: "Unauthorized"})
		return
	}

	var input account.EntryInput
	if err := decodeJSON(r, &input); err != nil {
		s.fail(w, badRequest("Invalid request body"))
		return
	}

	entry, err := s.account.UpsertEntry(r.Context(), userID, chi.URLParam(r, "key"), input)
	if err != nil {
		s.failAccount(w, err)
		return
	}
	s.write(w, "no-store", entry)
}

func (s *server) deleteEntry(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(r)
	if !ok {
		s.fail(w, appError{status: http.StatusUnauthorized, message: "Unauthorized"})
		return
	}

	if err := s.account.DeleteEntry(r.Context(), userID, chi.URLParam(r, "key")); err != nil {
		s.failAccount(w, err)
		return
	}
	s.write(w, "no-store", map[string]any{"deleted": true})
}

func (s *server) createPost(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(r)
	if !ok {
		s.fail(w, appError{status: http.StatusUnauthorized, message: "Unauthorized"})
		return
	}

	var body struct {
		Body     string `json:"body"`
		ImageURL string `json:"imageUrl"`
	}
	if err := decodeJSON(r, &body); err != nil {
		s.fail(w, badRequest("Invalid request body"))
		return
	}

	post, err := s.account.CreatePost(r.Context(), userID, body.Body, body.ImageURL)
	if err != nil {
		s.failAccount(w, err)
		return
	}
	s.write(w, "no-store", post)
}

func (s *server) deletePost(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(r)
	if !ok {
		s.fail(w, appError{status: http.StatusUnauthorized, message: "Unauthorized"})
		return
	}

	deleted, err := s.account.DeletePost(r.Context(), userID, chi.URLParam(r, "id"))
	if err != nil {
		s.failAccount(w, err)
		return
	}
	if !deleted {
		s.fail(w, appError{status: http.StatusNotFound, message: "Post not found"})
		return
	}
	s.write(w, "no-store", map[string]any{"deleted": true})
}

func (s *server) userProfile(w http.ResponseWriter, r *http.Request) {
	viewerID, _ := s.requireUser(r)
	profile, err := s.account.Profile(r.Context(), chi.URLParam(r, "username"), viewerID)
	if err != nil {
		s.failAccount(w, err)
		return
	}
	s.write(w, "public, max-age=60, stale-while-revalidate=300", profile)
}

func (s *server) userPosts(w http.ResponseWriter, r *http.Request) {
	page := positiveInt(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}

	posts, err := s.account.Posts(r.Context(), chi.URLParam(r, "username"), page, positiveInt(r.URL.Query().Get("limit")))
	if err != nil {
		s.failAccount(w, err)
		return
	}
	s.write(w, "public, max-age=30, stale-while-revalidate=120", posts)
}

func (s *server) userActivity(w http.ResponseWriter, r *http.Request) {
	page := positiveInt(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}

	viewerID, _ := s.requireUser(r)
	items, err := s.account.Activity(r.Context(), chi.URLParam(r, "username"), viewerID, page, positiveInt(r.URL.Query().Get("limit")))
	if err != nil {
		s.failAccount(w, err)
		return
	}
	s.write(w, "public, max-age=30, stale-while-revalidate=120", items)
}

func (s *server) requireUser(r *http.Request) (string, bool) {
	token := bearerToken(r)
	if token == "" {
		token = readCookie(r, accessCookie)
	}
	claims, err := s.account.ParseToken(token)
	if err != nil {
		return "", false
	}
	return claims.UserID, true
}

func (s *server) failAccount(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, account.ErrNotConfigured):
		s.fail(w, appError{status: http.StatusServiceUnavailable, message: "Authorization is not configured"})
	case errors.Is(err, account.ErrUnauthorized):
		s.fail(w, appError{status: http.StatusUnauthorized, message: "Unauthorized"})
	case errors.Is(err, account.ErrNotFound):
		s.fail(w, appError{status: http.StatusNotFound, message: "Not Found"})
	case errors.Is(err, account.ErrConflict):
		s.fail(w, appError{status: http.StatusConflict, message: "Username is already taken"})
	default:
		s.fail(w, badRequest(err.Error()))
	}
}

func (s *server) setSessionCookies(w http.ResponseWriter, r *http.Request, session account.Session) {
	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	writeCookie(w, accessCookie, session.AccessToken, session.ExpiresIn, secure)
	writeCookie(w, refreshCookie, session.RefreshToken, 30*24*3600, secure)
}

func (s *server) clearSessionCookies(w http.ResponseWriter, r *http.Request) {
	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	writeCookie(w, accessCookie, "", 0, secure)
	writeCookie(w, refreshCookie, "", 0, secure)
}

func writeCookie(w http.ResponseWriter, name, value string, maxAge int64, secure bool) {
	cookie := &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   int(maxAge),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
	}
	if maxAge == 0 {
		cookie.MaxAge = -1
		cookie.Expires = time.Unix(0, 0)
	}
	http.SetCookie(w, cookie)
}

func bearerToken(r *http.Request) string {
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
}

func readCookie(r *http.Request, name string) string {
	cookie, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func decodeJSON(r *http.Request, out any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	return decoder.Decode(out)
}

func frontendURL(redirectURI string) string {
	if redirectURI == "" {
		return "/"
	}
	trimmed := strings.TrimSuffix(redirectURI, "/")
	trimmed = strings.TrimSuffix(trimmed, "/api/v1/auth/callback")
	trimmed = strings.TrimSuffix(trimmed, "/auth/callback")
	if trimmed == "" {
		return "/"
	}
	return trimmed
}

func (s *server) avatarUploadURL(w http.ResponseWriter, r *http.Request) {
	s.assetUploadURL(w, r, "avatars")
}

func (s *server) bannerUploadURL(w http.ResponseWriter, r *http.Request) {
	s.assetUploadURL(w, r, "banners")
}

func (s *server) assetUploadURL(w http.ResponseWriter, r *http.Request, folder string) {
	userID, ok := s.requireUser(r)
	if !ok {
		s.fail(w, appError{status: http.StatusUnauthorized, message: "Unauthorized"})
		return
	}
	if !s.storage.Enabled() {
		s.fail(w, appError{status: http.StatusServiceUnavailable, message: "Storage is not configured"})
		return
	}

	var body struct {
		ContentType string `json:"contentType"`
	}
	if err := decodeJSON(r, &body); err != nil {
		s.fail(w, badRequest("Invalid request body"))
		return
	}

	extension, ok := imageExtension(body.ContentType)
	if !ok {
		s.fail(w, badRequest("contentType must be image/jpeg, image/png or image/webp"))
		return
	}

	key := folder + "/" + userID + "/" + randomKey() + extension
	uploadURL, err := s.storage.PresignPut(r.Context(), key, body.ContentType)
	if err != nil {
		s.fail(w, err)
		return
	}

	s.write(w, "no-store", map[string]any{
		"uploadUrl": uploadURL,
		"publicUrl": s.storage.PublicURL(key),
		"key":       key,
		"expiresIn": 600,
	})
}

func imageExtension(contentType string) (string, bool) {
	switch contentType {
	case "image/jpeg":
		return ".jpg", true
	case "image/png":
		return ".png", true
	case "image/webp":
		return ".webp", true
	}
	return "", false
}

func randomKey() string {
	buffer := make([]byte, 12)
	_, _ = rand.Read(buffer)
	return hex.EncodeToString(buffer)
}

func (s *server) listMyFavorites(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(r)
	if !ok {
		s.fail(w, appError{status: http.StatusUnauthorized, message: "Unauthorized"})
		return
	}

	favorites, err := s.account.FavoritesByID(r.Context(), userID, r.URL.Query().Get("type"))
	if err != nil {
		s.failAccount(w, err)
		return
	}
	s.write(w, "no-store", favorites)
}

func (s *server) addFavorite(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(r)
	if !ok {
		s.fail(w, appError{status: http.StatusUnauthorized, message: "Unauthorized"})
		return
	}

	var body struct {
		Title    string `json:"title"`
		Image    string `json:"image"`
		Subtitle string `json:"subtitle"`
	}
	if err := decodeJSON(r, &body); err != nil {
		s.fail(w, badRequest("Invalid request body"))
		return
	}

	favorite := account.FavoriteView{
		Type:     chi.URLParam(r, "type"),
		ID:       chi.URLParam(r, "id"),
		Title:    body.Title,
		Image:    body.Image,
		Subtitle: body.Subtitle,
	}
	if err := s.account.AddFavorite(r.Context(), userID, favorite); err != nil {
		s.failAccount(w, err)
		return
	}
	favorite.Title = strings.TrimSpace(favorite.Title)
	s.write(w, "no-store", favorite)
}

func (s *server) removeFavorite(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(r)
	if !ok {
		s.fail(w, appError{status: http.StatusUnauthorized, message: "Unauthorized"})
		return
	}

	if err := s.account.RemoveFavorite(r.Context(), userID, chi.URLParam(r, "type"), chi.URLParam(r, "id")); err != nil {
		s.failAccount(w, err)
		return
	}
	s.write(w, "no-store", map[string]any{"removed": true})
}

func (s *server) userFavorites(w http.ResponseWriter, r *http.Request) {
	viewerID, _ := s.requireUser(r)
	favorites, err := s.account.Favorites(r.Context(), chi.URLParam(r, "username"), r.URL.Query().Get("type"), viewerID)
	if err != nil {
		s.failAccount(w, err)
		return
	}
	s.write(w, "public, max-age=60, stale-while-revalidate=300", favorites)
}
