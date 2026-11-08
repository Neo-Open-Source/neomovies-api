package catalog

import (
	"net/url"
	"slices"
	"strings"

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
		Genres:        NormalizedGenres(record.Genres),
		Tags:          NormalizedGenres(record.Tags),
		Countries:     record.Countries,
		Studios:       record.Studios,
		AgeRating:     record.AgeRating,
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
	return NormalizeCard(card)
}

// NormalizeCard re-applies the output rules to a card decoded from storage.
func NormalizeCard(card Card) Card {
	genres, tags := SplitTerms(NormalizedGenres(append(append([]string{}, card.Genres...), card.Tags...)))
	card.Genres = genres
	card.Tags = tags
	card.GenresRu = LocalizedNames(card.Genres)
	card.TagsRu = LocalizedNames(card.Tags)
	card.Countries = CanonicalCountries(card.Countries)
	card.Poster = CanonicalPoster(card.Poster)
	card.Description = CleanText(card.Description)
	if card.Kind == KindMovie {
		card.Seasons, card.Episodes = nil, nil
		card.LastSeason, card.LastEpisode = nil, nil
	}
	return card
}

var noiseTitleTokens = map[string]bool{
	"pv": true, "пв": true, "recap": true, "recaps": true, "рекап": true, "рекапы": true,
	"trailer": true, "трейлер": true, "teaser": true, "тизер": true, "promo": true, "промо": true,
}

// Kinopoisk retired image.openmoviedb.com; the same assets are on the Yandex CDN.
func CanonicalPoster(poster *string) *string {
	if poster == nil {
		return nil
	}
	parsed, err := url.Parse(*poster)
	if err != nil || parsed.Host != "image.openmoviedb.com" {
		return poster
	}
	parsed.Host = "avatars.mds.yandex.net"
	parsed.Path = strings.Replace(parsed.Path, "/kinopoisk-images/", "/get-kinopoisk-image/", 1)
	return jsonx.Ptr(parsed.String())
}

func IsNoisyCard(card Card) bool {
	titles := []string{card.Title, derefString(card.TitleOriginal)}
	titles = append(titles, card.Aliases...)
	for _, title := range titles {
		for _, token := range SearchTokens(title) {
			if noiseTitleTokens[token] {
				return true
			}
		}
	}
	return false
}

func IsDisplayable(card Card) bool {
	if card.Poster == nil || *card.Poster == "" {
		return false
	}
	return card.Rating != nil && *card.Rating > 0
}

// IsLocalizedText rejects titles written only in CJK/Indic scripts: the
// catalog contract is Russian metadata, and such rows arrive untranslated.
func IsLocalizedText(value string) bool {
	for _, char := range value {
		switch {
		case char >= 'A' && char <= 'Z', char >= 'a' && char <= 'z':
			return true
		case char >= 'А' && char <= 'я', char == 'Ё', char == 'ё':
			return true
		}
	}
	return false
}

func IsFeedCard(card Card) bool {
	if !IsDisplayable(card) || !IsLocalizedText(card.Title) {
		return false
	}
	return card.Description != nil && strings.TrimSpace(*card.Description) != ""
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
		aNative := positive(a.ShikimoriID) && strings.HasPrefix(a.Key, "shikimori_")
		bNative := positive(b.ShikimoriID) && strings.HasPrefix(b.Key, "shikimori_")
		switch {
		case aNative && !bNative:
			return -1
		case !aNative && bNative:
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
		if distinctShikimoriEntries(other, card) {
			continue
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

// Kodik and Alloha often map every anime season to one kp/imdb record. Two
// different Shikimori ids are different works even when providers share ids.
func distinctShikimoriEntries(a, b Card) bool {
	return a.Kind == KindAnime && b.Kind == KindAnime &&
		positive(a.ShikimoriID) && positive(b.ShikimoriID) &&
		*a.ShikimoriID != *b.ShikimoriID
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
	if positive(card.AniListID) {
		identities = append(identities, "anilist:"+jsonx.Format(*card.AniListID))
	}
	if positive(card.MALID) {
		identities = append(identities, "mal:"+jsonx.Format(*card.MALID))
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
	return NormalizeCard(card)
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
	card.ReleaseDate = firstNonNil(card.ReleaseDate, item.ReleaseDate)
	card.Rating = firstNonNil(card.Rating, item.Rating)
	card.Votes = firstNonNil(card.Votes, item.Votes)
	if len(card.Genres) == 0 {
		card.Genres = nonNil(item.Genres)
	}
	if len(item.Tags) > 0 {
		card.Tags = UniqueStrings(append(card.Tags, item.Tags...))
	}
	if len(card.Countries) == 0 {
		card.Countries = nonNil(item.Countries)
	}
	if card.Kind == KindAnime {
		card.ShikimoriID = firstNonNil(card.ShikimoriID, item.ShikimoriID)
		card.AniListID = firstNonNil(card.AniListID, item.AniListID)
		card.MALID = firstNonNil(card.MALID, item.MALID)
		card.AniListRating = firstNonNil(card.AniListRating, item.AniListRating)
		card.AniListVotes = firstNonNil(card.AniListVotes, item.AniListVotes)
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
