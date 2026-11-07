package catalog

import (
	"testing"

	"openruntimes/handler/internal/platform/jsonx"
)

func TestDedupeCardsKeepsOneCopyOfTheSameWork(t *testing.T) {
	available := Card{Key: "kp_1", Kind: KindMovie, Title: "Фильм", Year: jsonx.Ptr(2020), KPID: jsonx.Ptr(1.0), Available: true}
	sameKey := Card{Key: "kp_1", Kind: KindMovie, Title: "Фильм (дубль)", Year: jsonx.Ptr(2020), KPID: jsonx.Ptr(1.0)}
	sameIMDB := Card{Key: "imdb_tt1", Kind: KindMovie, Title: "Фильм", Year: jsonx.Ptr(2020), IMDBID: text("tt1"), Available: true}
	otherYear := Card{Key: "kp_2", Kind: KindMovie, Title: "Фильм", Year: jsonx.Ptr(1990), Available: true}
	otherKind := Card{Key: "kp_3", Kind: KindTV, Title: "Фильм", Year: jsonx.Ptr(2020), Available: true}

	cards := DedupeCards([]Card{sameKey, available, sameIMDB, otherYear, otherKind})
	if len(cards) != 3 {
		t.Fatalf("cards = %d, want 3: %+v", len(cards), cards)
	}
	if !cards[0].Available {
		t.Error("available copy must come first")
	}
}

func TestDedupeCardsKeepsSameTitleDifferentYears(t *testing.T) {
	first := Card{Key: "kp_1", Kind: KindMovie, Title: "Дюна", Year: jsonx.Ptr(1984)}
	second := Card{Key: "kp_2", Kind: KindMovie, Title: "Дюна", Year: jsonx.Ptr(2021)}

	if cards := DedupeCards([]Card{first, second}); len(cards) != 2 {
		t.Errorf("cards = %d, want 2", len(cards))
	}
}
