package catalog

import (
	"slices"

	"openruntimes/handler/internal/platform/jsonx"
)

func DisplayRating(record *Record) *float64 {
	return candidateRating(record.Kind, record.Rating)
}

func PrimaryVotes(record *Record) *float64 {
	switch record.Kind {
	case KindAnime:
		return firstNonNil(record.Votes.Shikimori, record.Votes.AniList, record.Votes.IMDB, record.Votes.KP)
	case KindDorama:
		return firstNonNil(record.Votes.MyDramaList, record.Votes.IMDB, record.Votes.KP)
	}
	return firstNonNil(record.Votes.IMDB, record.Votes.KP)
}

func ToCard(record *Record) Card {
	card := Card{
		Key:           record.Key,
		Kind:          record.Kind,
		TMDBID:        record.TMDBID,
		KPID:          record.KPID,
		IMDBID:        record.IMDBID,
		ShikimoriID:   record.ShikimoriID,
		Title:         record.Title,
		TitleOriginal: record.TitleOriginal,
		Year:          record.Year,
		Poster:        record.Poster,
		Description:   record.Description,
		Rating:        DisplayRating(record),
		Votes:         PrimaryVotes(record),
		Genres:        record.Genres,
		Tags:          record.Tags,
		Countries:     record.Countries,
		Studios:       record.Studios,
		Status:        record.Status,
		Seasons:       record.Seasons,
		Episodes:      record.Episodes,
		LastSeason:    record.LastSeason,
		LastEpisode:   record.LastEpisode,
		UpdatedAt:     record.UpdatedAt,
	}

	if record.Kind != KindAnime {
		card.ShikimoriID = nil
	}

	return card
}

func IsDisplayable(card Card) bool {
	if card.Poster == nil || *card.Poster == "" {
		return false
	}
	return card.Rating != nil && *card.Rating > 0
}

func titleIdentity(card Card) string {
	return string(card.Kind) + ":" + NormalizeText(card.Title) + ":" + yearKey(card.Year)
}

func yearKey(year *int) string {
	if year == nil {
		return ""
	}
	return jsonx.Format(float64(*year))
}

func positive(value *float64) bool {
	return value != nil && *value > 0
}

// One work must appear once: same key, shared external ids, or same title with a
// compatible year (a missing year never proves a different work).
func DedupeCards(cards []Card) []Card {
	sorted := append([]Card{}, cards...)
	slices.SortStableFunc(sorted, func(a, b Card) int {
		switch {
		case a.Available && !b.Available:
			return -1
		case !a.Available && b.Available:
			return 1
		}
		return 0
	})

	unique := make([]Card, 0, len(sorted))
	for _, card := range sorted {
		if conflictsWithKept(unique, card) {
			continue
		}
		unique = append(unique, card)
	}
	return unique
}

func conflictsWithKept(kept []Card, card Card) bool {
	identities := cardIdentityIDs(card)
	for _, other := range kept {
		if other.Key == card.Key {
			return true
		}
		if anyIdentitySeen(cardIdentitySet(other), identities) {
			return true
		}
		if sameWorkTitle(other, card) {
			return true
		}
	}
	return false
}

func cardIdentitySet(card Card) map[string]bool {
	set := map[string]bool{}
	for _, identity := range cardIdentityIDs(card) {
		set[identity] = true
	}
	return set
}

func sameWorkTitle(a, b Card) bool {
	if a.Kind != b.Kind {
		return false
	}
	if NormalizeText(a.Title) != NormalizeText(b.Title) {
		return false
	}
	if a.Year == nil || b.Year == nil {
		return true
	}
	return *a.Year == *b.Year
}

func cardIdentityIDs(card Card) []string {
	identities := []string{}
	if positive(card.ShikimoriID) {
		identities = append(identities, "shikimori:"+jsonx.Format(*card.ShikimoriID))
	}
	if positive(card.KPID) {
		identities = append(identities, "kp:"+jsonx.Format(*card.KPID))
	}
	if card.IMDBID != nil && *card.IMDBID != "" {
		identities = append(identities, "imdb:"+*card.IMDBID)
	}
	if positive(card.TMDBID) {
		identities = append(identities, "tmdb:"+jsonx.Format(*card.TMDBID))
	}
	return identities
}

func anyIdentitySeen(seen map[string]bool, identities []string) bool {
	for _, identity := range identities {
		if seen[identity] {
			return true
		}
	}
	return false
}

func (r resolvedCandidate) card(now string) Card {
	if len(r.payloads) == 0 {
		return r.candidate.card(now)
	}

	var record *Record
	for _, payload := range r.payloads {
		record = MergeProvider(record, payload, now)
	}

	card := ToCard(record)
	card.Available = playable(r.payloads)
	fillFromCandidate(&card, r.candidate)
	return card
}

func playable(payloads []Payload) bool {
	for _, payload := range payloads {
		if payload.Alloha != nil {
			return true
		}
		if payload.Kodik != nil && payload.Kodik.Playable {
			return true
		}
	}
	return false
}

func fillFromCandidate(card *Card, item candidate) {
	card.TMDBID = firstNonNil(card.TMDBID, item.TMDBID)
	card.KPID = firstNonNil(card.KPID, item.KPID)
	card.IMDBID = firstNonNil(card.IMDBID, item.IMDBID)
	card.Poster = firstNonNil(card.Poster, item.Poster)
	card.Description = firstNonNil(card.Description, item.Description)
	card.Year = firstNonNil(card.Year, item.Year)
	card.Rating = firstNonNil(card.Rating, item.Rating)
	card.Votes = firstNonNil(card.Votes, item.Votes)
	if len(card.Genres) == 0 {
		card.Genres = nonNil(item.Genres)
	}
	if len(card.Countries) == 0 {
		card.Countries = nonNil(item.Countries)
	}
	if card.Kind == KindAnime {
		card.ShikimoriID = firstNonNil(card.ShikimoriID, item.ShikimoriID)
	}
	card.Aliases = UniqueStrings(append(card.Aliases, item.Aliases...))
}

func buildCards(resolved []resolvedCandidate) []Card {
	now := NowISO()
	available := []Card{}
	unavailable := []Card{}

	for _, item := range resolved {
		card := item.card(now)
		if card.Available {
			available = append(available, card)
		} else {
			unavailable = append(unavailable, card)
		}
	}

	return append(available, unavailable...)
}

func filterCardsByKind(cards []Card, kind *Kind) []Card {
	if kind == nil {
		return cards
	}

	filtered := []Card{}
	for _, card := range cards {
		if card.Kind == *kind {
			filtered = append(filtered, card)
		}
	}
	return filtered
}
