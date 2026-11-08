package catalog

import (
	"slices"

	"openruntimes/handler/internal/platform/jsonx"
)

func CreateRecord(key string, kind Kind) *Record {
	return &Record{
		Version:      1,
		Key:          key,
		Kind:         kind,
		Title:        "",
		Genres:       []string{},
		Tags:         []string{},
		Countries:    []string{},
		Studios:      []string{},
		Rating:       Metrics{},
		Votes:        Metrics{},
		Translations: []string{},
		Quality:      []string{},
		UpdatedAt:    EpochISO(),
	}
}

func ResolveKind(existing *Record, incoming Kind) Kind {
	if incoming == KindAnime || (existing != nil && existing.Kind == KindAnime) {
		return KindAnime
	}
	if incoming == KindDorama || (existing != nil && existing.Kind == KindDorama) {
		return KindDorama
	}
	return incoming
}

func PruneMetrics(values Metrics, kind Kind) Metrics {
	result := Metrics{KP: values.KP, IMDB: values.IMDB}
	if kind == KindAnime {
		result.Shikimori = values.Shikimori
		result.AniList = values.AniList
	}
	if kind == KindDorama {
		result.MyDramaList = values.MyDramaList
	}
	return result
}

func DeriveKind(record *Record) Kind {
	kodikSnapshot := record.Kodik
	allohaSnapshot := record.Alloha

	kodikKind := KindTV
	if kodikSnapshot != nil {
		kodikKind = KodikKind(&kodikSnapshot.Type, kodikSnapshot.Countries)
	}
	allohaCategory := 0.0
	allohaCountries := []string{}
	if allohaSnapshot != nil {
		if allohaSnapshot.CategoryID != nil {
			allohaCategory = *allohaSnapshot.CategoryID
		}
		allohaCountries = allohaSnapshot.Countries
	}

	switch {
	case positive(record.ShikimoriID),
		kodikSnapshot != nil && positive(kodikSnapshot.ShikimoriID),
		kodikKind == KindAnime,
		allohaCategory == 3,
		allohaCategory == 4:
		return KindAnime
	case kodikKind == KindDorama,
		allohaCategory == 6,
		allohaCategory == 2 && koreanPrimary(allohaCountries):
		return KindDorama
	}
	return record.Kind
}

func CompactRecord(record *Record) *Record {
	kind := DeriveKind(record)

	record.Kind = kind
	record.Tags = nonNil(record.Tags)
	record.Rating = PruneMetrics(record.Rating, kind)
	record.Votes = PruneMetrics(record.Votes, kind)
	if kind != KindAnime {
		record.ShikimoriID = nil
	}

	if kodikSnapshot := record.Kodik; kodikSnapshot != nil {
		kodikSnapshot.Ratings = PruneMetrics(kodikSnapshot.Ratings, kind)
		kodikSnapshot.Votes = PruneMetrics(kodikSnapshot.Votes, kind)
		if kind != KindAnime {
			kodikSnapshot.ShikimoriID = nil
		}
	}

	return record
}

func MergeProvider(existing *Record, payload Payload, now string) *Record {
	record := CreateRecord(payload.Key, payload.Kind)
	if existing != nil {
		copied := *existing
		record = &copied
	}

	kind := ResolveKind(existing, payload.Kind)
	record.Kind = kind
	record.Key = payload.Key

	var sourceUpdatedAt *string
	switch {
	case payload.Alloha != nil:
		mergeAlloha(record, payload.Alloha, kind)
		sourceUpdatedAt = payload.Alloha.Date
	case payload.Kodik != nil:
		mergeKodik(record, payload.Kodik, kind)
		sourceUpdatedAt = payload.Kodik.UpdatedAt
	}

	var existingUpdatedAt *string
	if existing != nil {
		existingUpdatedAt = &existing.UpdatedAt
	}
	if merged := jsonx.MaxString(existingUpdatedAt, sourceUpdatedAt); merged != nil {
		record.UpdatedAt = *merged
	} else {
		record.UpdatedAt = now
	}

	record = CompactRecord(record)
	record.Key = canonicalKey(record)
	return record
}

// The catalog key must not depend on the order provider payloads arrived in.
func canonicalKey(record *Record) string {
	switch {
	case record.Kind == KindAnime && positive(record.ShikimoriID):
		return ShikimoriKey(*record.ShikimoriID)
	case positive(record.KPID):
		return KpKey(*record.KPID)
	case record.IMDBID != nil && *record.IMDBID != "":
		return ImdbKey(*record.IMDBID)
	case positive(record.TMDBID):
		return TmdbKey(*record.TMDBID)
	}
	return record.Key
}

func mergeAlloha(record *Record, data *AllohaSnapshot, kind Kind) {
	record.Alloha = data

	if kind != KindAnime || record.Kodik == nil {
		if data.Name != "" {
			record.Title = data.Name
		}
		record.TitleOriginal = firstNonNil(data.OriginalName, record.TitleOriginal)
		record.Poster = firstNonNil(data.Poster, record.Poster)
		record.Description = firstNonNil(data.Description, record.Description)
	} else {
		record.Poster = firstNonNil(record.Kodik.Poster, data.Poster, record.Poster)
	}

	record.Year = firstNonNil(record.Year, data.Year)
	record.Genres = UniqueStrings(slices.Concat(record.Genres, data.Genres))
	record.Countries = UniqueStrings(slices.Concat(record.Countries, data.Countries))
	record.Rating = mergeMetrics(record.Rating, data.Ratings, kind != KindAnime)
	record.Translations = UniqueStrings(slices.Concat(record.Translations, SplitComma(data.Translation)))
	record.Quality = UniqueStrings(slices.Concat(record.Quality, SplitComma(data.Quality)))

	record.TMDBID = firstNonNil(record.TMDBID, data.TMDBID)
	record.KPID = firstNonNil(record.KPID, data.KPID)
	record.IMDBID = firstNonNil(record.IMDBID, data.IMDBID)

	record.Seasons = jsonx.Max(record.Seasons, data.LastSeason)
	record.LastSeason = jsonx.Max(record.LastSeason, data.LastSeason)
	record.LastEpisode = jsonx.Max(record.LastEpisode, data.LastEpisode)
	record.Episodes = jsonx.Max(record.Episodes, data.LastEpisode)
}

func mergeKodik(record *Record, data *KodikSnapshot, kind Kind) {
	merged := *data
	if record.Kodik != nil {
		merged.Translations = mergeTranslations(record.Kodik.Translations, data.Translations)
	}
	record.Kodik = &merged

	if kind == KindAnime {
		if merged.Title != "" {
			record.Title = merged.Title
		}
		record.TitleOriginal = firstNonNil(merged.TitleOriginal, record.TitleOriginal)
		record.Poster = firstNonNil(merged.Poster, record.Poster)
		record.Description = firstNonNil(merged.Description, record.Description)
	} else {
		if record.Title == "" {
			record.Title = merged.Title
		}
		if record.TitleOriginal == nil {
			record.TitleOriginal = merged.TitleOriginal
		}
		record.Poster = firstNonNil(record.Poster, merged.Poster)
		record.Description = firstNonNil(record.Description, merged.Description)
	}

	record.Year = firstNonNil(record.Year, merged.Year)
	record.Genres = UniqueStrings(slices.Concat(record.Genres, merged.Genres))
	record.Tags = UniqueStrings(slices.Concat(record.Tags, merged.Tags))
	record.Countries = UniqueStrings(slices.Concat(record.Countries, merged.Countries))
	record.Studios = UniqueStrings(slices.Concat(record.Studios, merged.Studios))
	record.AgeRating = firstNonNil(record.AgeRating, merged.AgeRating)
	record.Status = firstNonNil(record.Status, merged.Status)
	record.Rating = mergeMetrics(record.Rating, merged.Ratings, kind == KindAnime)
	record.Votes = mergeMetrics(record.Votes, merged.Votes, kind == KindAnime)

	for _, translation := range merged.Translations {
		record.Translations = UniqueStrings(slices.Concat(record.Translations, SplitComma(translation.Title)))
		record.Quality = UniqueStrings(slices.Concat(record.Quality, SplitComma(translation.Quality)))
	}

	if kind == KindAnime && positive(merged.ShikimoriID) {
		record.ShikimoriID = firstNonNil(record.ShikimoriID, merged.ShikimoriID)
	}
	record.KPID = firstNonNil(record.KPID, merged.KPID)
	record.IMDBID = firstNonNil(record.IMDBID, merged.IMDBID)

	record.Seasons = jsonx.Max(record.Seasons, merged.LastSeason)
	record.LastSeason = jsonx.Max(record.LastSeason, merged.LastSeason)
	record.LastEpisode = jsonx.Max(record.LastEpisode, merged.LastEpisode)
	record.Episodes = jsonx.Max(record.Episodes, merged.EpisodesTotal)
	record.Episodes = jsonx.Max(record.Episodes, merged.LastEpisode)
	record.CreatedAt = jsonx.MinString(record.CreatedAt, merged.CreatedAt)
}

func mergeMetrics(base Metrics, incoming Metrics, overwrite bool) Metrics {
	result := base
	mergeField(&result.KP, incoming.KP, overwrite)
	mergeField(&result.IMDB, incoming.IMDB, overwrite)
	mergeField(&result.Shikimori, incoming.Shikimori, overwrite)
	mergeField(&result.MyDramaList, incoming.MyDramaList, overwrite)
	mergeField(&result.AniList, incoming.AniList, overwrite)
	return result
}

func mergeField(target **float64, value *float64, overwrite bool) {
	if value == nil {
		return
	}
	if overwrite || *target == nil {
		*target = value
	}
}

func mergeTranslations(existing, incoming []KodikTranslationSnapshot) []KodikTranslationSnapshot {
	list := append([]KodikTranslationSnapshot{}, existing...)
	for _, translation := range incoming {
		index := slices.IndexFunc(list, func(item KodikTranslationSnapshot) bool {
			if translation.ID != nil && item.ID != nil {
				return *item.ID == *translation.ID
			}
			return sameString(item.Title, translation.Title) && sameString(item.Quality, translation.Quality)
		})
		if index == -1 {
			list = append(list, translation)
			continue
		}
		list[index] = translation
	}
	return list
}

func sameString(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func firstNonNil[T any](values ...*T) *T {
	for _, value := range values {
		if value != nil {
			return value
		}
	}
	return nil
}
