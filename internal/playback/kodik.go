package playback

import "openruntimes/handler/internal/provider/kodik"

func collectKodikSources(playlist *kodik.Playlist, options Options) []sourceInput {
	sources := []sourceInput{}

	for _, result := range playlist.Results {
		quality := result.Quality

		if len(result.Translations) == 0 {
			if result.Link == nil || *result.Link == "" {
				continue
			}
			sources = append(sources, sourceInput{
				provider: ProviderKodik,
				quality:  quality,
				url:      withKodikOptions(*result.Link, options),
			})
			continue
		}

		for _, translation := range result.Translations {
			pushKodikTranslation(&sources, translation, quality, options)
		}
	}

	return sources
}

func pushKodikTranslation(sources *[]sourceInput, translation kodik.PlaylistTranslation, quality *string, options Options) {
	added := false

	for _, season := range translation.Seasons {
		for _, episode := range season.Episodes {
			if episode.Link == "" {
				continue
			}
			seasonNumber, episodeNumber := season.Number, episode.Number
			*sources = append(*sources, sourceInput{
				provider:        ProviderKodik,
				translationID:   translation.ID,
				translation:     translation.Title,
				translationType: translation.Type,
				season:          &seasonNumber,
				episode:         &episodeNumber,
				quality:         quality,
				url:             withKodikOptions(episode.Link, options),
			})
			added = true
		}

		if len(season.Episodes) > 0 || season.Link == nil {
			continue
		}
		seasonNumber := season.Number
		*sources = append(*sources, sourceInput{
			provider:        ProviderKodik,
			translationID:   translation.ID,
			translation:     translation.Title,
			translationType: translation.Type,
			season:          &seasonNumber,
			quality:         quality,
			url:             withKodikOptions(*season.Link, options),
		})
		added = true
	}

	if added || translation.Link == nil {
		return
	}
	*sources = append(*sources, sourceInput{
		provider:        ProviderKodik,
		translationID:   translation.ID,
		translation:     translation.Title,
		translationType: translation.Type,
		quality:         quality,
		url:             withKodikOptions(*translation.Link, options),
	})
}
