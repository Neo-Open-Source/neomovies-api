package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"openruntimes/handler/internal/catalog"
	"openruntimes/handler/internal/config"
	"openruntimes/handler/internal/platform/httpx"
	"openruntimes/handler/internal/store"
)

const (
	providerNeoID = "neoid"
	scope         = "openid profile email"
)

var (
	ErrNotConfigured = errors.New("auth is not configured")
	ErrUnauthorized  = errors.New("unauthorized")
)

type Service struct {
	store   *store.Store
	catalog *catalog.Service
	http    *httpx.Client
	neo     config.NeoID
	auth    config.Auth
}

type User struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Bio         string `json:"bio"`
	Avatar      string `json:"avatar"`
	Banner      string `json:"banner"`
	Role        string `json:"role"`
	CreatedAt   string `json:"createdAt"`
}

type Session struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	ExpiresIn    int64  `json:"expiresIn"`
	User         User   `json:"user"`
}

type Claims struct {
	UserID string
	Email  string
	Role   string
}

func New(db *store.Store, neo config.NeoID, auth config.Auth, catalogService *catalog.Service) *Service {
	return &Service{store: db, catalog: catalogService, http: httpx.New(), neo: neo, auth: auth}
}

func (s *Service) Configured() bool {
	return s.neo.ClientID != "" && s.neo.ClientSecret != "" && s.neo.RedirectURI != "" && s.auth.JWTSecret != ""
}

func (s *Service) LoginURL(redirectURI, state, challenge, method string) (string, error) {
	if !s.Configured() {
		return "", ErrNotConfigured
	}
	if redirectURI == "" {
		redirectURI = s.neo.RedirectURI
	}

	values := url.Values{}
	values.Set("client_id", s.neo.ClientID)
	values.Set("redirect_uri", redirectURI)
	values.Set("response_type", "code")
	values.Set("scope", scope)
	if state != "" {
		values.Set("state", state)
	}
	if challenge != "" {
		values.Set("code_challenge", challenge)
	}
	if method != "" {
		values.Set("code_challenge_method", method)
	}

	return strings.TrimRight(s.neo.URL, "/") + "/api/v1/oauth/authorize?" + values.Encode(), nil
}

func (s *Service) Authenticate(ctx context.Context, code, redirectURI, userAgent string) (Session, error) {
	if !s.Configured() {
		return Session{}, ErrNotConfigured
	}
	if code == "" {
		return Session{}, errors.New("missing code")
	}
	if redirectURI == "" {
		redirectURI = s.neo.RedirectURI
	}

	token, err := s.exchangeCode(ctx, code, redirectURI)
	if err != nil {
		return Session{}, err
	}
	profile, err := s.profile(ctx, token)
	if err != nil {
		return Session{}, err
	}

	user, err := s.upsertUser(ctx, profile)
	if err != nil {
		return Session{}, err
	}
	return s.issue(ctx, user, userAgent)
}

func (s *Service) Refresh(ctx context.Context, refreshToken, userAgent string) (Session, error) {
	if !s.Configured() {
		return Session{}, ErrNotConfigured
	}
	if refreshToken == "" {
		return Session{}, errors.New("missing refresh token")
	}

	session, ok, err := s.store.SessionByHash(ctx, hashToken(refreshToken))
	if err != nil {
		return Session{}, err
	}
	if !ok || session.RevokedAt != "" || session.ExpiresAt <= nowISO() {
		return Session{}, ErrUnauthorized
	}
	consumed, err := s.store.ConsumeSession(ctx, session.ID, nowISO())
	if err != nil || !consumed {
		return Session{}, ErrUnauthorized
	}

	user, ok, err := s.store.UserByID(ctx, session.UserID)
	if err != nil || !ok {
		return Session{}, ErrUnauthorized
	}
	return s.issue(ctx, user, userAgent)
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	if refreshToken == "" {
		return nil
	}
	session, ok, err := s.store.SessionByHash(ctx, hashToken(refreshToken))
	if err != nil || !ok {
		return err
	}
	return s.store.RevokeSession(ctx, session.ID, nowISO())
}

func (s *Service) LogoutAll(ctx context.Context, userID string) error {
	return s.store.RevokeUserSessions(ctx, userID, nowISO())
}

func (s *Service) ParseToken(token string) (Claims, error) {
	if s.auth.JWTSecret == "" || token == "" {
		return Claims{}, ErrUnauthorized
	}

	parsed, err := jwt.Parse(token, func(parsed *jwt.Token) (any, error) {
		return []byte(s.auth.JWTSecret), nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(s.auth.Issuer), jwt.WithAudience(s.auth.Audience))
	if err != nil || !parsed.Valid {
		return Claims{}, ErrUnauthorized
	}

	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok || claims["type"] != "access" {
		return Claims{}, ErrUnauthorized
	}
	subject, _ := claims["sub"].(string)
	if subject == "" {
		return Claims{}, ErrUnauthorized
	}

	email, _ := claims["email"].(string)
	role, _ := claims["role"].(string)
	return Claims{UserID: subject, Email: email, Role: role}, nil
}

type neoProfile struct {
	ID          string
	Email       string
	Username    string
	DisplayName string
	Avatar      string
	Role        string
}

func (s *Service) exchangeCode(ctx context.Context, code, redirectURI string) (string, error) {
	body, err := json.Marshal(map[string]string{
		"grant_type":    "authorization_code",
		"code":          code,
		"redirect_uri":  redirectURI,
		"client_id":     s.neo.ClientID,
		"client_secret": s.neo.ClientSecret,
	})
	if err != nil {
		return "", err
	}

	var payload map[string]any
	request := httpx.Request{
		Method:  "POST",
		URL:     strings.TrimRight(s.neo.URL, "/") + "/api/v1/oauth/token",
		Timeout: 10 * time.Second,
		Headers: map[string]string{"Content-Type": "application/json", "Accept": "application/json"},
		Body:    body,
	}
	if err := s.http.FetchJSON(ctx, request, &payload); err != nil {
		return "", err
	}

	data := unwrap(payload)
	token, _ := data["access_token"].(string)
	if token == "" {
		token, _ = data["accessToken"].(string)
	}
	if token == "" {
		return "", errors.New("Neo ID did not return an access token")
	}
	return token, nil
}

func (s *Service) profile(ctx context.Context, token string) (neoProfile, error) {
	urls := []string{
		strings.TrimRight(s.neo.URL, "/") + "/api/v1/user/profile",
		strings.TrimRight(s.neo.URL, "/") + "/api/v1/oauth/userinfo",
	}

	var lastErr error
	for _, endpoint := range urls {
		var payload map[string]any
		request := httpx.Request{
			URL:     endpoint,
			Timeout: 8 * time.Second,
			Headers: map[string]string{
				"Accept":        "application/json",
				"User-Agent":    "NeoWatch/4.0 (+https://neome.uk)",
				"Authorization": "Bearer " + token,
			},
		}
		if err := s.http.FetchJSON(ctx, request, &payload); err != nil {
			lastErr = err
			continue
		}

		data := unwrap(payload)
		profile := neoProfile{
			ID:          firstString(data, "id", "sub"),
			Email:       firstString(data, "email"),
			Username:    firstString(data, "username"),
			DisplayName: firstString(data, "displayName", "name", "username"),
			Avatar:      firstString(data, "avatar", "picture"),
			Role:        firstString(data, "role"),
		}
		if profile.ID == "" {
			lastErr = errors.New("Neo ID did not return a user id")
			continue
		}
		return profile, nil
	}
	return neoProfile{}, lastErr
}

func (s *Service) upsertUser(ctx context.Context, profile neoProfile) (store.User, error) {
	existing, ok, err := s.store.UserByProviderSub(ctx, profile.ID)
	if err != nil {
		return store.User{}, err
	}

	if ok {
		changed := false
		if existing.Email == "" && profile.Email != "" {
			existing.Email = profile.Email
			changed = true
		}
		if existing.DisplayName == "" && profile.DisplayName != "" {
			existing.DisplayName = profile.DisplayName
			changed = true
		}
		if existing.AvatarURL == "" && profile.Avatar != "" {
			existing.AvatarURL = profile.Avatar
			changed = true
		}
		if changed {
			existing.UpdatedAt = nowISO()
			if err := s.store.UpdateUser(ctx, existing); err != nil {
				return store.User{}, err
			}
		}
		return existing, nil
	}

	username, err := s.uniqueUsername(ctx, usernameFrom(profile))
	if err != nil {
		return store.User{}, err
	}

	user := store.User{
		ID:          randomID(),
		Provider:    providerNeoID,
		ProviderSub: profile.ID,
		Email:       profile.Email,
		Username:    username,
		DisplayName: profile.DisplayName,
		AvatarURL:   profile.Avatar,
		Role:        roleOr(profile.Role),
		CreatedAt:   nowISO(),
		UpdatedAt:   nowISO(),
	}
	if err := s.store.CreateUser(ctx, user); err != nil {
		return store.User{}, err
	}
	return user, nil
}

func (s *Service) issue(ctx context.Context, user store.User, userAgent string) (Session, error) {
	access, err := s.signAccess(user)
	if err != nil {
		return Session{}, err
	}

	refresh := randomToken()
	session := store.Session{
		ID:        randomID(),
		UserID:    user.ID,
		TokenHash: hashToken(refresh),
		UserAgent: userAgent,
		CreatedAt: nowISO(),
		ExpiresAt: time.Now().Add(s.auth.RefreshTTL).UTC().Format(isoLayout),
	}
	if err := s.store.CreateSession(ctx, session); err != nil {
		return Session{}, err
	}

	return Session{
		AccessToken:  access,
		RefreshToken: refresh,
		ExpiresIn:    int64(s.auth.AccessTTL / time.Second),
		User:         toUser(user),
	}, nil
}

func (s *Service) signAccess(user store.User) (string, error) {
	claims := jwt.MapClaims{
		"sub":   user.ID,
		"email": user.Email,
		"role":  user.Role,
		"type":  "access",
		"iss":   s.auth.Issuer,
		"aud":   s.auth.Audience,
		"iat":   time.Now().Unix(),
		"exp":   time.Now().Add(s.auth.AccessTTL).Unix(),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.auth.JWTSecret))
}

func (s *Service) uniqueUsername(ctx context.Context, base string) (string, error) {
	for attempt := 0; attempt < 20; attempt++ {
		candidate := base
		if attempt > 0 {
			candidate = base + "-" + fmt.Sprint(attempt+1)
		}
		_, taken, err := s.store.UserByUsername(ctx, candidate)
		if err != nil {
			return "", err
		}
		if !taken {
			return candidate, nil
		}
	}
	return base + "-" + randomToken()[:6], nil
}

func toUser(user store.User) User {
	return User{
		ID:          user.ID,
		Email:       user.Email,
		Username:    user.Username,
		DisplayName: user.DisplayName,
		Bio:         user.Bio,
		Avatar:      user.AvatarURL,
		Banner:      user.BannerURL,
		Role:        user.Role,
		CreatedAt:   user.CreatedAt,
	}
}

func usernameFrom(profile neoProfile) string {
	source := profile.Username
	if source == "" {
		source = profile.DisplayName
	}
	if source == "" && strings.Contains(profile.Email, "@") {
		source = profile.Email[:strings.Index(profile.Email, "@")]
	}
	if source == "" {
		source = "user"
	}

	var builder strings.Builder
	for _, symbol := range strings.ToLower(source) {
		switch {
		case symbol >= 'a' && symbol <= 'z', symbol >= '0' && symbol <= '9':
			builder.WriteRune(symbol)
		case symbol == '_' || symbol == '-' || symbol == '.':
			builder.WriteByte('_')
		case symbol > 127:
			builder.WriteByte('_')
		}
	}

	username := strings.Trim(builder.String(), "_")
	if len(username) < 3 {
		username = "user_" + username
	}
	if len(username) > 24 {
		username = username[:24]
	}
	return username
}

func unwrap(payload map[string]any) map[string]any {
	if data, ok := payload["data"].(map[string]any); ok {
		if okValue, exists := payload["ok"].(bool); !exists || okValue {
			return data
		}
	}
	return payload
}

func firstString(data map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := data[key].(string); ok && value != "" {
			return value
		}
	}
	return ""
}

func roleOr(role string) string {
	if role == "" {
		return "user"
	}
	return role
}

func randomToken() string {
	buffer := make([]byte, 32)
	_, _ = rand.Read(buffer)
	return base64.RawURLEncoding.EncodeToString(buffer)
}

func randomID() string {
	buffer := make([]byte, 16)
	_, _ = rand.Read(buffer)
	return hex.EncodeToString(buffer)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

const isoLayout = "2006-01-02T15:04:05.000Z07:00"

func nowISO() string {
	return time.Now().UTC().Format(isoLayout)
}

func (s *Service) UserByID(ctx context.Context, id string) (User, error) {
	user, ok, err := s.store.UserByID(ctx, id)
	if err != nil {
		return User{}, err
	}
	if !ok {
		return User{}, ErrNotFound
	}
	return toUser(user), nil
}
