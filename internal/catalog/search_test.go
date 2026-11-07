package catalog

import (
	"strings"
	"testing"
)

func TestSearchDocKeepsAliasPhraseContiguous(t *testing.T) {
	card := Card{
		Key:           "shikimori_54233",
		Kind:          KindAnime,
		Title:         "Прошепчу тебе песню о любви",
		TitleOriginal: text("Sasayaku You ni Koi Utau"),
		Aliases:       []string{"Whisper Me a Love Song", "Sasayaku You ni Koi wo Utau"},
	}

	terms := strings.Join(SearchDoc(card, "").Terms, " ")
	if !strings.Contains(terms, "sasayaku you ni koi wo utau") {
		t.Fatalf("terms = %q, want the full romaji alias as a contiguous phrase", terms)
	}
}
