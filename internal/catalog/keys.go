package catalog

import (
	"regexp"

	"openruntimes/handler/internal/platform/jsonx"
)

var keySeparators = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

func sanitizeKeyPart(value string) string {
	return keySeparators.ReplaceAllString(value, "_")
}

func KpKey(kpID float64) string {
	return "kp_" + jsonx.Format(kpID)
}

func ImdbKey(imdbID string) string {
	return "imdb_" + sanitizeKeyPart(imdbID)
}

func TmdbKey(tmdbID float64) string {
	return "tmdb_" + jsonx.Format(tmdbID)
}

func ShikimoriKey(shikimoriID float64) string {
	return "shikimori_" + jsonx.Format(shikimoriID)
}

func AllohaKey(tokenMovie string) string {
	return "alloha_" + sanitizeKeyPart(tokenMovie)
}

func KodikKey(id string) string {
	return "kodik_" + sanitizeKeyPart(id)
}

func AniListKey(aniListID float64) string {
	return "anilist_" + jsonx.Format(aniListID)
}

func MalKey(malID float64) string {
	return "mal_" + jsonx.Format(malID)
}
