package catalog

import (
	"testing"

	"openruntimes/handler/internal/platform/jsonx"
)

func TestCanonicalKeyPrefersShikimoriForAnime(t *testing.T) {
	record := CreateRecord("kodik_abc", KindAnime)
	record.ShikimoriID = jsonx.Ptr(123.0)
	record.KPID = jsonx.Ptr(500.0)
	record.IMDBID = text("tt500")
	record.TMDBID = jsonx.Ptr(100.0)

	if got := canonicalKey(record); got != "shikimori_123" {
		t.Errorf("canonicalKey = %q, want shikimori_123", got)
	}
}

func TestCanonicalKeyPrefersKinopoiskForMovies(t *testing.T) {
	record := CreateRecord("kodik_abc", KindMovie)
	record.KPID = jsonx.Ptr(500.0)
	record.IMDBID = text("tt500")
	record.TMDBID = jsonx.Ptr(100.0)

	if got := canonicalKey(record); got != "kp_500" {
		t.Errorf("canonicalKey = %q, want kp_500", got)
	}
}

func TestCanonicalKeyFallsBackToExistingKey(t *testing.T) {
	record := CreateRecord("alloha_token", KindMovie)

	if got := canonicalKey(record); got != "alloha_token" {
		t.Errorf("canonicalKey = %q, want alloha_token", got)
	}
}

func TestMergeCandidatesJoinsSameTitleAndYear(t *testing.T) {
	results := metadataResults{
		kinopoisk: []candidate{{
			KPID:      jsonx.Ptr(500.0),
			Kind:      KindMovie,
			Title:     "Фильм",
			Year:      jsonx.Ptr(2020),
			Rating:    jsonx.Ptr(7.8),
			Sources:   1,
			Countries: []string{"US"},
		}},
		tmdb: []candidate{{
			TMDBID:        jsonx.Ptr(100.0),
			Kind:          KindMovie,
			Title:         "Фильм",
			TitleOriginal: text("Film"),
			Year:          jsonx.Ptr(2020),
			Poster:        text("https://img.example/film.jpg"),
			Sources:       1,
		}},
	}

	merged := mergeCandidates(results)
	if len(merged) != 1 {
		t.Fatalf("merged %d candidates, want 1", len(merged))
	}
	if merged[0].key() == "" || merged[0].TMDBID == nil || merged[0].KPID == nil {
		t.Errorf("merged candidate lost ids: %+v", merged[0])
	}
	if merged[0].Sources != 2 {
		t.Errorf("sources = %d, want 2", merged[0].Sources)
	}
	if merged[0].Poster == nil {
		t.Error("merged candidate lost the tmdb poster")
	}
}

func TestMergeCandidatesKeepsDifferentYearsApart(t *testing.T) {
	results := metadataResults{
		kinopoisk: []candidate{{KPID: jsonx.Ptr(500.0), Kind: KindMovie, Title: "Терминатор", Year: jsonx.Ptr(1984)}},
		tmdb:      []candidate{{TMDBID: jsonx.Ptr(200.0), Kind: KindMovie, Title: "Терминатор", Year: jsonx.Ptr(2024)}},
	}

	if merged := mergeCandidates(results); len(merged) != 2 {
		t.Errorf("merged %d candidates, want 2", len(merged))
	}
}

func TestMergeCandidatesDoesNotJoinOnEmptyIdentities(t *testing.T) {
	results := metadataResults{
		tmdb: []candidate{
			{TMDBID: jsonx.Ptr(100.0), Kind: KindMovie, Title: "Первый"},
			{TMDBID: jsonx.Ptr(200.0), Kind: KindMovie, Title: "Второй"},
		},
	}

	if merged := mergeCandidates(results); len(merged) != 2 {
		t.Errorf("merged %d candidates, want 2", len(merged))
	}
}

func TestMergeCandidatesMakesAnimeSticky(t *testing.T) {
	results := metadataResults{
		shikimori: []candidate{{ShikimoriID: jsonx.Ptr(20.0), Kind: KindAnime, Title: "Наруто", Year: jsonx.Ptr(2002)}},
		tmdb:      []candidate{{TMDBID: jsonx.Ptr(46260.0), Kind: KindTV, Title: "Наруто", Year: jsonx.Ptr(2002)}},
	}

	merged := mergeCandidates(results)
	if len(merged) != 1 || merged[0].Kind != KindAnime {
		t.Fatalf("merged = %+v, want one anime candidate", merged)
	}
}
