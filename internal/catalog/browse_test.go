package catalog

import (
	"testing"

	"openruntimes/handler/internal/platform/jsonx"
)

func TestBrowseCursorRoundTrip(t *testing.T) {
	token := "https://kodik-api.com/list?next=abc&x=1&y=2"
	encoded := EncodeBrowseCursor(BrowseCursor{AllohaPage: 3, KodikNext: &token})

	decoded := DecodeBrowseCursor(encoded)
	if decoded.AllohaPage != 3 {
		t.Errorf("allohaPage = %d, want 3", decoded.AllohaPage)
	}
	if decoded.KodikNext == nil || *decoded.KodikNext != token {
		t.Errorf("kodikNext = %v, want %q", decoded.KodikNext, token)
	}
}

func TestBrowseCursorDecodesInvalidValuesToFirstPage(t *testing.T) {
	for _, value := range []string{"", "AAAA", "{}"} {
		cursor := DecodeBrowseCursor(value)
		if cursor.AllohaPage != 1 {
			t.Errorf("DecodeBrowseCursor(%q).AllohaPage = %d, want 1", value, cursor.AllohaPage)
		}
		if cursor.KodikNext != nil {
			t.Errorf("DecodeBrowseCursor(%q).KodikNext = %v, want nil", value, *cursor.KodikNext)
		}
	}
}

func TestUniqueCardsDropsDuplicatesAndUndisplayable(t *testing.T) {
	first := Card{Key: "kp_1", Kind: KindMovie, Title: "Фильм", Year: jsonx.Ptr(2024), Poster: text("https://p"), Rating: jsonx.Ptr(7.0)}
	second := Card{Key: "imdb_tt1", Kind: KindMovie, Title: "Фильм", Year: jsonx.Ptr(2024), Poster: text("https://p"), Rating: jsonx.Ptr(8.0)}
	third := Card{Key: "kp_2", Kind: KindMovie, Title: "Другой", Poster: text("https://p"), Rating: jsonx.Ptr(6.0)}
	fourth := Card{Key: "kp_3", Kind: KindTV, Title: "Без постера", Rating: jsonx.Ptr(6.0)}
	fifth := Card{Key: "kp_4", Kind: KindTV, Title: "Без рейтинга", Poster: text("https://p")}

	cards := uniqueCards([]Card{first, second, third, fourth, fifth}, nil)

	if len(cards) != 2 {
		t.Fatalf("uniqueCards returned %d cards, want 2: %v", len(cards), keysOf(cards))
	}
	if cards[0].Key != "kp_1" || cards[1].Key != "kp_2" {
		t.Errorf("keys = %v, want [kp_1 kp_2]", keysOf(cards))
	}
}

func TestUniqueCardsFiltersByKind(t *testing.T) {
	anime := KindAnime
	movie := Card{Key: "kp_1", Kind: KindMovie, Title: "Фильм", Poster: text("https://p"), Rating: jsonx.Ptr(7.0)}
	series := Card{Key: "shikimori_2", Kind: anime, Title: "Ани", Poster: text("https://p"), Rating: jsonx.Ptr(7.0)}

	cards := uniqueCards([]Card{movie, series}, &anime)
	if len(cards) != 1 || cards[0].Key != "shikimori_2" {
		t.Errorf("cards = %v, want only the anime", keysOf(cards))
	}
}

func TestInterleaveKeepsEveryGroupVisible(t *testing.T) {
	left := []Card{{Key: "l1"}, {Key: "l2"}, {Key: "l3"}}
	right := []Card{{Key: "r1"}}

	merged := keysOf(interleave(left, right))
	want := []string{"l1", "r1", "l2", "l3"}

	if len(merged) != len(want) {
		t.Fatalf("interleave = %v, want %v", merged, want)
	}
	for index, key := range want {
		if merged[index] != key {
			t.Fatalf("interleave = %v, want %v", merged, want)
		}
	}
}

func keysOf(cards []Card) []string {
	keys := make([]string, 0, len(cards))
	for _, card := range cards {
		keys = append(keys, card.Key)
	}
	return keys
}
