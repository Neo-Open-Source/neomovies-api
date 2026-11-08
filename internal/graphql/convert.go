package graphql

import (
	"fmt"

	"openruntimes/handler/internal/calendar"
	"openruntimes/handler/internal/catalog"
	"openruntimes/handler/internal/media"
	"openruntimes/handler/internal/playback"
)

func parseKind(value *string) (*catalog.Kind, error) {
	if value == nil || *value == "" {
		return nil, nil
	}

	kind := catalog.Kind(*value)
	switch kind {
	case catalog.KindMovie, catalog.KindTV, catalog.KindAnime, catalog.KindDorama:
		return &kind, nil
	}
	return nil, fmt.Errorf("unknown kind %q", *value)
}

func intValue(value *int32) int {
	if value == nil {
		return 0
	}
	return int(*value)
}

func int32Value(value *int) *int32 {
	if value == nil {
		return nil
	}
	converted := int32(*value)
	return &converted
}

func toCard(item catalog.Card) *card {
	item = catalog.NormalizeCard(item)
	return &card{
		Key:           item.Key,
		Kind:          string(item.Kind),
		TMDBID:        item.TMDBID,
		KPID:          item.KPID,
		IMDBID:        item.IMDBID,
		ShikimoriID:   item.ShikimoriID,
		AniListID:     item.AniListID,
		MALID:         item.MALID,
		AniListRating: item.AniListRating,
		AniListVotes:  item.AniListVotes,
		Title:         item.Title,
		TitleOriginal: item.TitleOriginal,
		Year:          int32Value(item.Year),
		ReleaseDate:   item.ReleaseDate,
		Poster:        catalog.CanonicalPoster(item.Poster),
		Description:   item.Description,
		Rating:        item.Rating,
		Votes:         item.Votes,
		Genres:        nonNil(item.Genres),
		GenresRu:      nonNil(item.GenresRu),
		Tags:          nonNil(item.Tags),
		TagsRu:        nonNil(item.TagsRu),
		Countries:     nonNil(item.Countries),
		Studios:       nonNil(item.Studios),
		Status:        statusText(item.Status),
		Seasons:       item.Seasons,
		Episodes:      item.Episodes,
		LastSeason:    item.LastSeason,
		LastEpisode:   item.LastEpisode,
		AgeRating:     item.AgeRating,
		Available:     item.Available,
	}
}

func statusText(status *catalog.Status) *string {
	if status == nil {
		return nil
	}
	text := string(*status)
	return &text
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func toMedia(item media.Item) *mediaItem {
	genres := make([]genre, 0, len(item.Genres))
	for _, value := range item.Genres {
		genres = append(genres, genre{ID: value.ID, Name: value.Name})
	}

	seasons := make([]mediaSeason, 0, len(item.Seasons))
	for _, value := range item.Seasons {
		seasons = append(seasons, mediaSeason{
			SeasonNumber: value.SeasonNumber,
			EpisodeCount: value.EpisodeCount,
			Name:         value.Name,
			AirDate:      value.AirDate,
			Poster:       value.Poster,
		})
	}

	return &mediaItem{
		MediaType:        item.MediaType,
		TMDBID:           item.TMDBID,
		Title:            item.Title,
		OriginalTitle:    item.OriginalTitle,
		Overview:         item.Overview,
		Poster:           item.Poster,
		Backdrop:         item.Backdrop,
		ReleaseDate:      item.ReleaseDate,
		Genres:           genres,
		VoteAverage:      item.VoteAverage,
		VoteCount:        item.VoteCount,
		Popularity:       item.Popularity,
		Runtime:          item.Runtime,
		NumberOfSeasons:  item.NumberOfSeasons,
		NumberOfEpisodes: item.NumberOfEpisodes,
		Status:           item.Status,
		Tagline:          item.Tagline,
		Seasons:          seasons,
		IMDBID:           item.IMDBID,
		KPID:             item.KPID,
		ShikimoriID:      item.ShikimoriID,
		Available:        item.Available,
		Providers:        nonNil(item.Providers),
		CatalogKey:       item.CatalogKey,
		AgeRating:        item.AgeRating,
		Logo:             item.Logo,
		Logos:            nonNil(item.Logos),
		ProviderRating:   item.ProviderRating,
		ProviderVotes:    item.ProviderVotes,
	}
}

func toCharacters(raw []media.Character) []*mediaCharacter {
	characters := make([]*mediaCharacter, 0, len(raw))
	for _, value := range raw {
		characters = append(characters, &mediaCharacter{
			ID:          value.ID,
			Name:        value.Name,
			NameRussian: value.NameRussian,
			Image:       value.Image,
			Role:        value.Role,
			Seiyuu:      nonNil(value.Seiyuu),
		})
	}
	return characters
}

func toCredits(raw media.Credits) *credits {
	out := &credits{
		Cast: make([]castMember, 0, len(raw.Cast)),
		Crew: make([]crewMember, 0, len(raw.Crew)),
	}
	for _, member := range raw.Cast {
		out.Cast = append(out.Cast, castMember{
			ID: member.ID, Name: member.Name, Character: member.Character,
			Profile: member.Profile, Order: member.Order,
		})
	}
	for _, member := range raw.Crew {
		out.Crew = append(out.Crew, crewMember{
			ID: member.ID, Name: member.Name, Job: member.Job,
			Department: member.Department, Profile: member.Profile,
		})
	}
	return out
}

func toPlayback(item playback.Media) *playbackMedia {
	seasons := make([]playbackSeason, 0, len(item.Seasons))
	for _, season := range item.Seasons {
		episodes := make([]playbackEpisode, 0, len(season.Episodes))
		for _, episode := range season.Episodes {
			translations := make([]playbackTranslation, 0, len(episode.Translations))
			for _, translation := range episode.Translations {
				qualities := make([]playbackQuality, 0, len(translation.Qualities))
				for _, quality := range translation.Qualities {
					providers := make([]playbackProvider, 0, len(quality.Providers))
					for _, source := range quality.Providers {
						providers = append(providers, playbackProvider{
							Provider: string(source.Provider),
							Quality:  source.Quality,
							URL:      source.URL,
							Type:     source.Type,
						})
					}
					qualities = append(qualities, playbackQuality{Quality: quality.Quality, Providers: providers})
				}
				translations = append(translations, playbackTranslation{
					Name:      translation.Name,
					Type:      translation.Type,
					Qualities: qualities,
				})
			}
			episodes = append(episodes, playbackEpisode{
				Episode:      int32Value(episode.Episode),
				Translations: translations,
			})
		}
		seasons = append(seasons, playbackSeason{Season: int32Value(season.Season), Episodes: episodes})
	}

	var kind *string
	if item.Kind != nil {
		value := string(*item.Kind)
		kind = &value
	}

	return &playbackMedia{
		Kind: kind,
		IDs: playbackIDs{
			KPID:        item.IDs.KPID,
			IMDBID:      item.IDs.IMDBID,
			TMDBID:      item.IDs.TMDBID,
			ShikimoriID: item.IDs.ShikimoriID,
		},
		Seasons: seasons,
	}
}

func toCalendar(result calendar.Result) *calendarResult {
	items := make([]calendarItem, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, calendarItem{
			Provider:        item.Provider,
			Kind:            item.Kind,
			Event:           item.Event,
			ID:              item.ID,
			TMDBID:          item.TMDBID,
			Title:           item.Title,
			TitleOriginal:   item.TitleOriginal,
			Poster:          item.Poster,
			Season:          item.Season,
			Episode:         item.Episode,
			AirsAt:          item.AirsAt,
			DurationMinutes: item.DurationMinutes,
			Status:          item.Status,
			EpisodesTotal:   item.EpisodesTotal,
			EpisodesAired:   item.EpisodesAired,
			Country:         item.Country,
			CatalogKey:      item.CatalogKey,
			Available:       item.Available,
		})
	}

	return &calendarResult{
		Source:       result.Source,
		GeneratedAt:  result.GeneratedAt,
		Items:        items,
		Page:         int32(result.Page),
		TotalPages:   int32(result.TotalPages),
		TotalResults: int32(result.TotalResults),
	}
}

func toCollection(item media.Collection) collection {
	return collection{
		Slug:        item.Slug,
		Title:       item.Title,
		Description: item.Description,
		Kind:        item.Kind,
		Covers:      nonNil(item.Covers),
		Total:       int32(item.Total),
	}
}

func toCollectionPage(page media.CollectionPage) *collectionPage {
	items := make([]collectionItem, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, collectionItem{
			Key:           item.Key,
			Kind:          item.Kind,
			KPID:          item.KPID,
			IMDBID:        item.IMDBID,
			Title:         item.Title,
			TitleOriginal: item.TitleOriginal,
			Year:          item.Year,
			Poster:        catalog.CanonicalPoster(item.Poster),
			Rating:        item.Rating,
			Genres:        nonNil(item.Genres),
			Available:     item.Available,
			CatalogKey:    item.CatalogKey,
		})
	}

	return &collectionPage{
		Collection:   toCollection(page.Collection),
		Items:        items,
		Page:         int32(page.Page),
		TotalPages:   int32(page.TotalPages),
		TotalResults: int32(page.TotalResults),
	}
}
