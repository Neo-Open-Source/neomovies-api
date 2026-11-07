package catalog

import (
	"testing"

	"openruntimes/handler/internal/platform/jsonx"
	"openruntimes/handler/internal/provider/alloha"
	"openruntimes/handler/internal/provider/kodik"
)

func TestCanonicalGenre(t *testing.T) {
	cases := map[string]string{
		"Комедия":          "comedy",
		"мелодрама":        "romance",
		"Боевые искусства": "martial-arts",
		"аниме":            "",
		"Драма":            "drama",
		"Корейское":        "корейское",
	}

	for raw, want := range cases {
		if got := CanonicalGenre(raw); got != want {
			t.Errorf("CanonicalGenre(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestCanonicalCountry(t *testing.T) {
	if got := CanonicalCountry("Южная Корея"); got != "KR" {
		t.Errorf("CanonicalCountry = %q, want KR", got)
	}
	if got := CanonicalCountry("Гренландия"); got != "ГРЕНЛАНДИЯ" {
		t.Errorf("CanonicalCountry fallback = %q", got)
	}
}

func TestAllohaKind(t *testing.T) {
	cases := []struct {
		category  string
		countries []string
		want      Kind
	}{
		{"3", nil, KindAnime},
		{"6", nil, KindDorama},
		{"2", []string{"KR"}, KindDorama},
		{"2", []string{"US"}, KindTV},
		{"5", nil, KindTV},
		{"1", nil, KindMovie},
	}

	for _, testCase := range cases {
		category := number(t, testCase.category)
		got := AllohaKind(jsonx.Ptr(category.Value), testCase.countries)
		if got != testCase.want {
			t.Errorf("AllohaKind(%s, %v) = %v, want %v", testCase.category, testCase.countries, got, testCase.want)
		}
	}
}

func TestKodikKind(t *testing.T) {
	cases := []struct {
		value     string
		countries []string
		want      Kind
	}{
		{"anime-serial", nil, KindAnime},
		{"dorama", nil, KindDorama},
		{"serial", []string{"KR"}, KindDorama},
		{"serial", []string{"RU"}, KindTV},
		{"movie", nil, KindMovie},
		{"documentary", nil, KindMovie},
	}

	for _, testCase := range cases {
		if got := KodikKind(text(testCase.value), testCase.countries); got != testCase.want {
			t.Errorf("KodikKind(%q, %v) = %v, want %v", testCase.value, testCase.countries, got, testCase.want)
		}
	}
}

func TestNormalizeKodikBuildsShikimoriKeyAndAnimeRatings(t *testing.T) {
	payload, ok := NormalizeKodik(kodik.RawItem{
		ID:          text("65f1c2a4b3"),
		Title:       text("Тест"),
		Type:        text("anime-serial"),
		KinopoiskID: number(t, "123"),
		ShikimoriID: number(t, "456"),
		MaterialData: &kodik.MaterialData{
			AnimeGenres:     []string{"Сёнэн"},
			AnimePosterURL:  text("https://example.test/poster.jpg"),
			ShikimoriRating: number(t, "8.1"),
			ShikimoriVotes:  number(t, "1000"),
		},
	})
	if !ok {
		t.Fatal("NormalizeKodik returned false")
	}

	if payload.Key != "shikimori_456" {
		t.Errorf("key = %q, want shikimori_456", payload.Key)
	}
	if payload.Kind != KindAnime {
		t.Errorf("kind = %q, want anime", payload.Kind)
	}
	if payload.Kodik.ShikimoriID == nil || *payload.Kodik.ShikimoriID != 456 {
		t.Errorf("shikimoriId = %v, want 456", payload.Kodik.ShikimoriID)
	}
	if payload.Kodik.Ratings.Shikimori == nil || *payload.Kodik.Ratings.Shikimori != 8.1 {
		t.Errorf("shikimori rating = %v, want 8.1", payload.Kodik.Ratings.Shikimori)
	}
	if len(payload.Kodik.Genres) != 1 || payload.Kodik.Genres[0] != "shounen" {
		t.Errorf("genres = %v, want [shounen]", payload.Kodik.Genres)
	}
}

func TestNormalizeKodikDoramaKeepsMyDramaListAndDropsKodikShikimori(t *testing.T) {
	payload, ok := NormalizeKodik(kodik.RawItem{
		ID:          text("aaa"),
		Title:       text("Дорама"),
		Type:        text("foreign-serial"),
		ShikimoriID: number(t, "77"),
		MaterialData: &kodik.MaterialData{
			Countries:         []string{"Южная Корея"},
			MyDramaListRating: number(t, "7.9"),
			MyDramaListTags:   []string{"Романтика"},
		},
	})
	if !ok {
		t.Fatal("NormalizeKodik returned false")
	}

	if payload.Kind != KindDorama {
		t.Fatalf("kind = %q, want dorama", payload.Kind)
	}
	if payload.Kodik.ShikimoriID != nil {
		t.Errorf("dorama kept shikimoriId %v", *payload.Kodik.ShikimoriID)
	}
	if payload.Kodik.Ratings.MyDramaList == nil || *payload.Kodik.Ratings.MyDramaList != 7.9 {
		t.Errorf("mydramalist rating = %v", payload.Kodik.Ratings.MyDramaList)
	}
	if len(payload.Kodik.Tags) != 1 || payload.Kodik.Tags[0] != "romance" {
		t.Errorf("tags = %v, want [romance]", payload.Kodik.Tags)
	}
}

func TestNormalizeAllohaKeyPreference(t *testing.T) {
	payload, ok := NormalizeAlloha(alloha.RawItem{
		TokenMovie:  text("abc123"),
		Name:        text("Фильм"),
		Year:        number(t, "2024"),
		CategoryID:  number(t, "1"),
		IMDBID:      text("tt123456"),
		KinopoiskID: number(t, "987"),
	})
	if !ok {
		t.Fatal("NormalizeAlloha returned false")
	}

	if payload.Key != "kp_987" {
		t.Errorf("key = %q, want kp_987", payload.Key)
	}
	if payload.Kind != KindMovie {
		t.Errorf("kind = %q, want movie", payload.Kind)
	}
}

func TestNormalizeRejectsItemsWithoutIdentity(t *testing.T) {
	if _, ok := NormalizeAlloha(alloha.RawItem{Name: text("Без id")}); ok {
		t.Error("alloha without ids normalized")
	}
	if _, ok := NormalizeKodik(kodik.RawItem{Title: text("Без id")}); ok {
		t.Error("kodik without id normalized")
	}
}
