package catalog

import (
	"encoding/json"
	"strings"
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
		"махо-седзе":       "mahou-shoujo",
		"сёдзё":            "shoujo",
		"дзёсэй":           "josei",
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
		{"2", []string{"KR", "US"}, KindDorama},
		{"2", []string{"US", "KR", "JP"}, KindTV},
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
		{"serial", []string{"KR", "US"}, KindDorama},
		{"serial", []string{"US", "KR"}, KindTV},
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
	if len(payload.Kodik.Tags) != 1 || payload.Kodik.Tags[0] != "shounen" {
		t.Errorf("tags = %v, want [shounen]", payload.Kodik.Tags)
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
	if len(payload.Kodik.Genres) != 1 || payload.Kodik.Genres[0] != "romance" {
		t.Errorf("genres = %v, want [romance]", payload.Kodik.Genres)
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

func TestAgeRatingMapping(t *testing.T) {
	cases := []struct {
		minimal float64
		mpaa    string
		want    string
	}{
		{minimal: 16, want: "16+"},
		{minimal: 18, mpaa: "R", want: "18+"},
		{minimal: 0, mpaa: "PG-13", want: "12+"},
		{minimal: 0, mpaa: "TV-MA", want: "18+"},
		{minimal: 0, mpaa: "", want: ""},
	}

	for _, test := range cases {
		got := KodikAgeRating(test.minimal, test.mpaa)
		if test.want == "" {
			if got != nil {
				t.Errorf("minimal=%v mpaa=%q => %q, want nil", test.minimal, test.mpaa, *got)
			}
			continue
		}
		if got == nil || *got != test.want {
			t.Errorf("minimal=%v mpaa=%q => %v, want %q", test.minimal, test.mpaa, got, test.want)
		}
	}
}

func TestHistoricalCountryAliases(t *testing.T) {
	cases := map[string]string{
		"СССР":           "SU",
		"Soviet Union":   "SU",
		"Чехословакия":   "CS",
		"Югославия":      "YU",
		"ГДР":            "DD",
		"Северная Корея": "KP",
	}
	for input, want := range cases {
		if got := CanonicalCountry(input); got != want {
			t.Errorf("CanonicalCountry(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestCardOmitsEmptyOptionalFields(t *testing.T) {
	payload, err := json.Marshal(Card{Key: "kp_1", Kind: KindMovie, Title: "Фильм"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, field := range []string{"status", "seasons", "episodes", "tags", "studios", "ageRating"} {
		if strings.Contains(string(payload), `"`+field+`"`) {
			t.Errorf("empty field %q must be omitted: %s", field, payload)
		}
	}
}

func TestCleanTextRemovesStrayBrackets(t *testing.T) {
	cases := map[string]string{
		"] Идзуку рано осознал":             "Идзуку рано осознал",
		"Изнывающий от скуки ] Рюк бросает": "Изнывающий от скуки Рюк бросает",
		"стать ], сильнейшим ниндзя":        "стать, сильнейшим ниндзя",
	}
	for input, want := range cases {
		if got := CleanText(&input); got == nil || *got != want {
			t.Errorf("CleanText(%q) = %v, want %q", input, got, want)
		}
	}
}
