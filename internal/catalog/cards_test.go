package catalog

import (
	"slices"
	"testing"
)

func TestCardGenresAreCanonicalAndSorted(t *testing.T) {
	card := resolvedCandidate{
		candidate: candidate{Kind: KindAnime, Title: "Аниме"},
		payloads: []Payload{{
			Provider: "kodik",
			Key:      "shikimori_1",
			Kind:     KindAnime,
			Kodik: &KodikSnapshot{
				Title:     "Аниме",
				Genres:    []string{"Романтика", "юри", "School", "драма", "аниме", "romance"},
				Tags:      []string{"Школа", "юри"},
				AgeRating: text("18+"),
			},
		}},
	}.card(NowISO())

	if card.Seasons != nil || card.Episodes != nil {
		t.Errorf("anime seasons = %v/%v", card.Seasons, card.Episodes)
	}

	wantGenres := []string{"drama", "romance"}
	if !slices.Equal(card.Genres, wantGenres) {
		t.Errorf("genres = %v, want %v", card.Genres, wantGenres)
	}
	wantTags := []string{"school", "yuri"}
	if !slices.Equal(card.Tags, wantTags) {
		t.Errorf("tags = %v, want %v", card.Tags, wantTags)
	}
	if !slices.Equal(card.GenresRu, []string{"Драма", "Романтика"}) {
		t.Errorf("genresRu = %v", card.GenresRu)
	}
	if !slices.Equal(card.TagsRu, []string{"Школа", "Юри"}) {
		t.Errorf("tagsRu = %v", card.TagsRu)
	}
	if card.AgeRating == nil || *card.AgeRating != "18+" {
		t.Errorf("ageRating = %v, want 18+", card.AgeRating)
	}
}

func TestMovieCardDropsSeasonFields(t *testing.T) {
	season := 1.0
	card := resolvedCandidate{
		candidate: candidate{Kind: KindMovie, Title: "Фильм"},
		payloads: []Payload{{
			Provider: "kodik",
			Key:      "kp_1",
			Kind:     KindMovie,
			Kodik:    &KodikSnapshot{Title: "Фильм", LastSeason: &season, LastEpisode: &season, EpisodesTotal: &season},
		}},
	}.card(NowISO())

	if card.Seasons != nil || card.Episodes != nil || card.LastSeason != nil || card.LastEpisode != nil {
		t.Errorf("movie seasons = %v/%v/%v/%v", card.Seasons, card.Episodes, card.LastSeason, card.LastEpisode)
	}
}

func TestDedupeKeepsDistinctShikimoriSeasons(t *testing.T) {
	kp := 1228854.0
	one, two := 38256.0, 41530.0
	cards := []Card{
		{Key: "shikimori_38256", Kind: KindAnime, ShikimoriID: &one, KPID: &kp, Title: "Записи о магии [ТВ-1]", Year: ptrInt(2020)},
		{Key: "shikimori_41530", Kind: KindAnime, ShikimoriID: &two, KPID: &kp, Title: "Записи о магии [ТВ-2]", Year: ptrInt(2021)},
	}

	if unique := DedupeCards(cards); len(unique) != 2 {
		t.Fatalf("unique = %d, want both seasons kept", len(unique))
	}
}

func ptrInt(value int) *int {
	return &value
}

func TestLocalizedNamesCoverAniListTags(t *testing.T) {
	slugs := []string{
		"acting", "aromantic", "athletics", "meta", "pov", "primarily-teen-cast",
		"restaurant", "school-club", "trains", "writing", "found-family",
		"memory-manipulation", "witch", "twins",
	}
	names := LocalizedNames(slugs)
	for index, name := range names {
		if name == slugs[index] {
			t.Errorf("tag %q has no Russian name", slugs[index])
		}
	}
}

func TestLocalizedNamesDropUnknownSlugs(t *testing.T) {
	names := LocalizedNames([]string{"adapted-from-a-webtook-vote-tags", "comedy"})
	if len(names) != 1 || names[0] != "Комедия" {
		t.Errorf("names = %v, want only the localized term", names)
	}
}
