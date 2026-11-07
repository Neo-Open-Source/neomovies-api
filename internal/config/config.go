package config

import (
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Kodik struct {
	BaseURL     string
	Token       string
	CalendarURL string
}

type Alloha struct {
	BaseURL string
	Token   string
}

type TMDB struct {
	BaseURL string
	APIKey  string
	Token   string
}

type Kinopoisk struct {
	BaseURL string
	Token   string
}

type Turso struct {
	URL   string
	Token string
}

type Upstash struct {
	URL   string
	Token string
}

type NeoID struct {
	URL          string
	ClientID     string
	ClientSecret string
	RedirectURI  string
}

type R2 struct {
	Endpoint      string
	AccountID     string
	AccessKey     string
	SecretKey     string
	Bucket        string
	PublicBaseURL string
}

type Auth struct {
	JWTSecret  string
	Issuer     string
	Audience   string
	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

type Config struct {
	Port      int
	Kodik     Kodik
	Alloha    Alloha
	TMDB      TMDB
	Kinopoisk Kinopoisk
	Turso     Turso
	Upstash   Upstash
	NeoID     NeoID
	Auth      Auth
	R2        R2
}

func Load() Config {
	godotenv.Load()

	return Config{
		Port: readInt("PORT", 3000),
		Kodik: Kodik{
			BaseURL:     read("KODIK_API_URL", "https://kodik-api.com"),
			Token:       read("KODIK_TOKEN", ""),
			CalendarURL: read("KODIK_CALENDAR_URL", "https://dumps.kodikres.com/calendar.json"),
		},
		Alloha: Alloha{
			BaseURL: read("ALLOHA_API_URL", "https://api.apbugall.org/"),
			Token:   read("ALLOHA_TOKEN", ""),
		},
		TMDB: TMDB{
			BaseURL: read("TMDB_API_URL", "https://api.themoviedb.org/3"),
			APIKey:  read("TMDB_API_KEY", ""),
			Token:   read("TMDB_ACCESS_TOKEN", ""),
		},
		Kinopoisk: Kinopoisk{
			BaseURL: read("KINOPOISK_API_URL", "https://kinopoiskapiunofficial.tech/api/v2.1"),
			Token:   read("KINOPOISK_TOKEN", ""),
		},
		Turso: Turso{
			URL:   read("TURSO_DATABASE_URL", ""),
			Token: read("TURSO_AUTH_TOKEN", ""),
		},
		Upstash: Upstash{
			URL:   read("UPSTASH_REDIS_REST_URL", ""),
			Token: read("UPSTASH_REDIS_REST_TOKEN", ""),
		},
		NeoID: NeoID{
			URL:          read("NEO_ID_URL", "https://id.neome.uk"),
			ClientID:     read("NEO_ID_CLIENT_ID", ""),
			ClientSecret: read("NEO_ID_CLIENT_SECRET", ""),
			RedirectURI:  read("NEO_ID_REDIRECT_URI", ""),
		},
		R2: R2{
			Endpoint:      read("R2_ENDPOINT", ""),
			AccountID:     read("R2_ACCOUNT_ID", ""),
			AccessKey:     read("R2_ACCESS_KEY_ID", ""),
			SecretKey:     read("R2_SECRET_ACCESS_KEY", ""),
			Bucket:        read("R2_BUCKET", ""),
			PublicBaseURL: read("R2_PUBLIC_BASE_URL", ""),
		},
		Auth: Auth{
			JWTSecret:  read("JWT_SECRET", ""),
			Issuer:     read("AUTH_JWT_ISSUER", "neowatch"),
			Audience:   read("AUTH_JWT_AUDIENCE", "neowatch-api"),
			AccessTTL:  time.Duration(readInt("AUTH_ACCESS_TTL_SECONDS", 900)) * time.Second,
			RefreshTTL: time.Duration(readInt("AUTH_REFRESH_TTL_SECONDS", 2592000)) * time.Second,
		},
	}
}

func read(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}

func readInt(key string, fallback int) int {
	value, err := strconv.Atoi(read(key, ""))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}
