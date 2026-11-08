package catalog

import (
	"slices"
	"strings"

	"openruntimes/handler/internal/platform/jsonx"
	"openruntimes/handler/internal/provider/anilist"
	"openruntimes/handler/internal/provider/kinopoisk"
	"openruntimes/handler/internal/provider/shikimori"
	"openruntimes/handler/internal/provider/tmdb"
)

type candidate struct {
	TMDBID        *float64
	KPID          *float64
	IMDBID        *string
	ShikimoriID   *float64
	AniListID     *float64
	MALID         *float64
	AniListRating *float64
	AniListVotes  *float64
	Kind          Kind
	Title         string
	TitleOriginal *string
	Description   *string
	Year          *int
	ReleaseDate   *string
	Poster        *string
	Rating        *float64
	Votes         *float64
	Genres        []string
	Tags          []string
	Countries     []string
	Status        *Status
	Aliases       []string
	Sources       int
}

type metadataResults struct {
	kinopoisk []candidate
	shikimori []candidate
	kodik     []candidate
	tmdb      []candidate
	anilist   []candidate
}

func (c candidate) key() string {
	switch {
	case c.KPID != nil && *c.KPID > 0:
		return KpKey(*c.KPID)
	case c.IMDBID != nil && *c.IMDBID != "":
		return ImdbKey(*c.IMDBID)
	case c.TMDBID != nil && *c.TMDBID > 0:
		return TmdbKey(*c.TMDBID)
	case c.ShikimoriID != nil && *c.ShikimoriID > 0:
		return ShikimoriKey(*c.ShikimoriID)
	case c.AniListID != nil && *c.AniListID > 0:
		return AniListKey(*c.AniListID)
	case c.MALID != nil && *c.MALID > 0:
		return MalKey(*c.MALID)
	}
	return ""
}

func (c candidate) card(now string) Card {
	card := Card{
		Key:           c.key(),
		Kind:          c.Kind,
		TMDBID:        c.TMDBID,
		KPID:          c.KPID,
		IMDBID:        c.IMDBID,
		Title:         c.Title,
		TitleOriginal: c.TitleOriginal,
		Year:          c.Year,
		ReleaseDate:   c.ReleaseDate,
		Poster:        c.Poster,
		Description:   c.Description,
		Rating:        c.Rating,
		Votes:         c.Votes,
		Genres:        NormalizedGenres(c.Genres),
		Tags:          NormalizedGenres(c.Tags),
		Countries:     nonNil(c.Countries),
		Studios:       []string{},
		Status:        c.Status,
		UpdatedAt:     now,
	}
	if c.Kind == KindAnime {
		card.ShikimoriID = c.ShikimoriID
	}
	if c.Kind == KindAnime {
		card.AniListID = c.AniListID
		card.MALID = c.MALID
		card.AniListRating = c.AniListRating
		card.AniListVotes = c.AniListVotes
	}
	card.Aliases = c.Aliases
	return NormalizeCard(card)
}

func candidateFromTMDB(result tmdb.Result) candidate {
	kind := KindMovie
	if result.Kind() == "tv" {
		kind = KindTV
		if result.Language == "ko" {
			kind = KindDorama
		}
	}

	return candidate{
		TMDBID:        jsonx.Ptr(result.ID),
		Kind:          kind,
		Title:         result.TitleText(),
		TitleOriginal: textOrNil(result.OriginalTitleText()),
		Description:   textOrNil(result.Overview),
		Year:          result.Year(),
		ReleaseDate:   textOrNil(result.Date()),
		Poster:        result.Poster(),
		Rating:        positiveRating(result.VoteAverage),
		Votes:         positiveRating(result.VoteCount),
		Genres:        []string{},
		Countries:     []string{},
		Aliases:       titleAliases(result.TitleText(), result.OriginalTitleText()),
		Sources:       1,
	}
}

func candidateFromKinopoisk(result kinopoisk.Result) candidate {
	return candidate{
		KPID:          jsonx.Ptr(result.FilmID),
		IMDBID:        textOrNil(result.IMDBID),
		Kind:          kinopoiskKind(result),
		Title:         result.Title(),
		TitleOriginal: textOrNil(result.OriginalTitle()),
		Description:   textOrNil(result.Description),
		Year:          result.YearValue(),
		Poster:        result.PosterValue(),
		Rating:        result.RatingValue(),
		Votes:         positiveRating(result.RatingVoteCount),
		Genres:        CanonicalGenres(result.GenreNames()),
		Countries:     CanonicalCountries(result.CountryNames()),
		Aliases:       titleAliases(result.Title(), result.OriginalTitle()),
		Sources:       1,
	}
}

func candidateFromShikimori(result shikimori.Result) candidate {
	return candidate{
		ShikimoriID:   jsonx.Ptr(result.ID),
		Kind:          KindAnime,
		Title:         result.Title(),
		TitleOriginal: textOrNil(result.Name),
		Year:          result.Year(),
		ReleaseDate:   textOrNil(result.AiredOn),
		Poster:        result.Poster(),
		Rating:        result.Rating(),
		Genres:        CanonicalGenres(result.GenreNames()),
		Countries:     []string{},
		Aliases:       titleAliases(append([]string{result.Title(), result.Name}, append(result.English, result.Japanese...)...)...),
		Sources:       1,
	}
}

func candidateFromAniList(media anilist.Media) candidate {
	item := candidate{
		AniListID:     jsonx.Ptr(media.ID),
		Kind:          KindAnime,
		Title:         media.TitleText(),
		TitleOriginal: textOrNil(media.Title.Romaji),
		Description:   textOrNil(media.Description),
		Year:          media.Year(),
		ReleaseDate:   textOrNil(media.Date()),
		Poster:        media.Poster(),
		Rating:        media.Rating(),
		Votes:         positiveRating(media.Popularity),
		Genres:        CanonicalGenres(media.Genres),
		Countries:     []string{},
		Aliases:       titleAliases(media.TitleText(), media.Title.English, media.Title.Romaji),
		Sources:       1,
	}
	item.AniListRating = media.Rating()
	item.AniListVotes = positiveRating(media.Popularity)
	for _, tag := range media.Tags {
		if tag.Rank < 20 || tag.IsMediaSpoiler {
			continue
		}
		item.Tags = append(item.Tags, tag.Name)
	}
	if media.IDMal > 0 {
		item.MALID = jsonx.Ptr(media.IDMal)
	}
	return item
}

func kinopoiskKind(result kinopoisk.Result) Kind {
	countries := CanonicalCountries(result.CountryNames())
	switch {
	case strings.Contains(result.Type, "ANIME"):
		return KindAnime
	case isSeriesType(result.Type) && slices.Contains(countries, "KR"):
		return KindDorama
	case isSeriesType(result.Type):
		return KindTV
	}
	return KindMovie
}

func isSeriesType(value string) bool {
	return strings.Contains(value, "SERIES") || strings.Contains(value, "SHOW")
}

func mergeCandidates(results metadataResults) []candidate {
	merged := []candidate{}

	for _, group := range [][]candidate{results.kinopoisk, results.shikimori, results.kodik, results.tmdb, results.anilist} {
		for _, incoming := range group {
			index := slices.IndexFunc(merged, func(existing candidate) bool {
				return sameCandidate(existing, incoming)
			})
			if index == -1 {
				merged = append(merged, incoming)
				continue
			}
			merged[index] = mergeCandidate(merged[index], incoming)
		}
	}

	return merged
}

func sameCandidate(a, b candidate) bool {
	if sharesIdentity(a, b) {
		return true
	}
	if a.Year != nil && b.Year != nil && *a.Year != *b.Year {
		return false
	}
	if sameTitle(a.Title, b.Title) {
		return kindsCompatible(a.Kind, b.Kind)
	}
	return aliasesIntersect(a, b) && kindsCompatible(a.Kind, b.Kind)
}

func aliasesIntersect(a, b candidate) bool {
	seen := map[string]bool{}
	for _, alias := range append(a.Aliases, a.Title) {
		if normalized := NormalizeText(alias); normalized != "" {
			seen[normalized] = true
		}
	}
	for _, alias := range append(b.Aliases, b.Title) {
		if normalized := NormalizeText(alias); normalized != "" && seen[normalized] {
			return true
		}
	}
	return false
}

func sharesIdentity(a, b candidate) bool {
	return sameNumber(a.KPID, b.KPID) ||
		sameNumber(a.TMDBID, b.TMDBID) ||
		sameNumber(a.ShikimoriID, b.ShikimoriID) ||
		sameNumber(a.AniListID, b.AniListID) ||
		sameNumber(a.MALID, b.MALID) ||
		sameIdentityString(a.IMDBID, b.IMDBID)
}

func sameIdentityString(a, b *string) bool {
	return a != nil && b != nil && *a != "" && *a == *b
}

func sameNumber(a, b *float64) bool {
	return a != nil && b != nil && *a == *b
}

func sameTitle(a, b string) bool {
	return NormalizeText(a) != "" && NormalizeText(a) == NormalizeText(b)
}

func kindsCompatible(a, b Kind) bool {
	if a == b {
		return true
	}
	return (a == KindAnime || a == KindDorama || b == KindAnime || b == KindDorama)
}

func mergeCandidate(base, incoming candidate) candidate {
	base.Sources++

	base.TMDBID = firstNonNil(base.TMDBID, incoming.TMDBID)
	base.KPID = firstNonNil(base.KPID, incoming.KPID)
	base.IMDBID = firstNonNil(base.IMDBID, incoming.IMDBID)
	base.ShikimoriID = firstNonNil(base.ShikimoriID, incoming.ShikimoriID)
	base.AniListID = firstNonNil(base.AniListID, incoming.AniListID)
	base.MALID = firstNonNil(base.MALID, incoming.MALID)
	base.AniListRating = firstNonNil(base.AniListRating, incoming.AniListRating)
	base.AniListVotes = firstNonNil(base.AniListVotes, incoming.AniListVotes)
	base.TitleOriginal = firstNonNil(base.TitleOriginal, incoming.TitleOriginal)
	base.Description = firstNonNil(base.Description, incoming.Description)
	base.Poster = firstNonNil(base.Poster, incoming.Poster)
	base.Year = firstNonNil(base.Year, incoming.Year)
	base.ReleaseDate = firstNonNil(base.ReleaseDate, incoming.ReleaseDate)
	base.Rating = firstNonNil(base.Rating, incoming.Rating)
	base.Votes = firstNonNil(base.Votes, incoming.Votes)
	base.Status = firstNonNil(base.Status, incoming.Status)
	base.Genres = UniqueStrings(slices.Concat(base.Genres, incoming.Genres))
	base.Tags = UniqueStrings(slices.Concat(base.Tags, incoming.Tags))
	base.Countries = UniqueStrings(slices.Concat(base.Countries, incoming.Countries))
	base.Aliases = UniqueStrings(slices.Concat(base.Aliases, incoming.Aliases))

	if incoming.Kind == KindAnime || base.Kind == KindAnime {
		base.Kind = KindAnime
	}
	if incoming.Kind == KindDorama || base.Kind == KindDorama {
		base.Kind = KindDorama
	}

	return base
}

func rankCandidates(candidates []candidate, query string) []candidate {
	type scored struct {
		item  candidate
		score float64
	}

	now := NowISO()
	ranked := make([]scored, 0, len(candidates))
	for _, item := range candidates {
		score := relevance(item.card(now), query) + float64(item.Sources)*6
		ranked = append(ranked, scored{item: item, score: score})
	}

	slices.SortStableFunc(ranked, func(a, b scored) int {
		switch {
		case a.score > b.score:
			return -1
		case a.score < b.score:
			return 1
		}
		return 0
	})

	sorted := make([]candidate, 0, len(ranked))
	for _, entry := range ranked {
		sorted = append(sorted, entry.item)
	}
	return sorted
}

func filterByKind(candidates []candidate, kind *Kind) []candidate {
	if kind == nil {
		return candidates
	}

	filtered := []candidate{}
	for _, item := range candidates {
		if item.Kind == *kind {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func textOrNil(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func positiveRating(value float64) *float64 {
	if value <= 0 {
		return nil
	}
	return jsonx.Ptr(value)
}

func candidateFromPayload(payload *Payload) candidate {
	snapshot := payload.Kodik
	if snapshot == nil {
		return candidate{}
	}

	return candidate{
		KPID:          snapshot.KPID,
		IMDBID:        snapshot.IMDBID,
		ShikimoriID:   snapshot.ShikimoriID,
		Kind:          payload.Kind,
		Title:         snapshot.Title,
		TitleOriginal: snapshot.TitleOriginal,
		Description:   snapshot.Description,
		Year:          snapshot.Year,
		Poster:        snapshot.Poster,
		Rating:        candidateRating(payload.Kind, snapshot.Ratings),
		Votes:         candidateRating(payload.Kind, snapshot.Votes),
		Genres:        snapshot.Genres,
		Countries:     snapshot.Countries,
		Status:        snapshot.Status,
		Aliases:       titleAliases(snapshot.Title, derefString(snapshot.TitleOriginal)),
		Sources:       1,
	}
}

func titleAliases(values ...string) []string {
	aliases := []string{}
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			aliases = append(aliases, trimmed)
		}
	}
	return UniqueStrings(aliases)
}

func candidateRating(kind Kind, values Metrics) *float64 {
	switch kind {
	case KindAnime:
		return firstNonNil(values.Shikimori, values.AniList, values.KP, values.IMDB)
	case KindDorama:
		return firstNonNil(values.MyDramaList, values.KP, values.IMDB)
	}
	return firstNonNil(values.KP, values.IMDB)
}

func searchableCandidate(item candidate) bool {
	if item.Poster == nil || *item.Poster == "" {
		return false
	}
	if item.Rating != nil && *item.Rating > 0 {
		return true
	}
	return item.Status != nil && *item.Status == StatusAnons
}

func candidateMatchesTokens(item candidate, tokens []string) bool {
	if len(tokens) == 0 {
		return true
	}

	titles := []string{item.Title}
	if item.TitleOriginal != nil {
		titles = append(titles, *item.TitleOriginal)
	}
	haystack := NormalizeText(strings.Join(titles, " "))

	matched := 0
	partial := false
	for _, token := range tokens {
		if strings.Contains(haystack, token) {
			matched++
			if len([]rune(token)) >= 4 {
				partial = true
			}
		}
	}
	return matched == len(tokens) || partial
}
