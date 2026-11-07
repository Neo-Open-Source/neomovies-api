package playback

import (
	"strconv"

	"openruntimes/handler/internal/provider/alloha"
)

func collectAllohaSources(data alloha.RawItem, options Options) []sourceInput {
	sources := []sourceInput{}

	if len(data.Seasons) > 0 {
		collectAllohaSeasons(&sources, data, options)
	} else {
		collectAllohaMovie(&sources, data, options)
	}

	return sources
}

func collectAllohaSeasons(sources *[]sourceInput, data alloha.RawItem, options Options) {
	for seasonKey, season := range data.Seasons {
		seasonNumber := positiveInt(season.Season)
		if seasonNumber == nil {
			seasonNumber = parseIntPointer(seasonKey)
		}

		if len(season.Episodes) == 0 {
			if url := text(season.Iframe); url != nil {
				*sources = append(*sources, sourceInput{
					provider:    ProviderAlloha,
					translation: text(data.Translation),
					season:      seasonNumber,
					quality:     text(data.Quality),
					url:         withAllohaOptions(*url, Options{HideUI: options.HideUI}),
				})
			}
			continue
		}

		for episodeKey, episode := range season.Episodes {
			episodeNumber := positiveInt(episode.Episode)
			if episodeNumber == nil {
				episodeNumber = parseIntPointer(episodeKey)
			}

			if len(episode.Translation) > 0 {
				for translationKey, translation := range episode.Translation {
					pushAllohaTranslation(sources, parseFloatPointer(translationKey), translation, data, seasonNumber, episodeNumber, options)
				}
				continue
			}

			if url := text(episode.Iframe); url != nil {
				*sources = append(*sources, sourceInput{
					provider:    ProviderAlloha,
					translation: text(data.Translation),
					season:      seasonNumber,
					episode:     episodeNumber,
					quality:     text(data.Quality),
					url:         withAllohaOptions(*url, Options{HideUI: options.HideUI}),
				})
			}
		}
	}
}

func collectAllohaMovie(sources *[]sourceInput, data alloha.RawItem, options Options) {
	for translationKey, translation := range data.TranslationIframe {
		pushAllohaTranslation(sources, parseFloatPointer(translationKey), translation, data, nil, nil, options)
	}
	if len(data.TranslationIframe) > 0 {
		return
	}

	if url := text(data.Iframe); url != nil {
		*sources = append(*sources, sourceInput{
			provider:    ProviderAlloha,
			translation: text(data.Translation),
			quality:     text(data.Quality),
			url:         withAllohaOptions(*url, Options{HideUI: options.HideUI}),
		})
	}
}

func pushAllohaTranslation(
	sources *[]sourceInput,
	translationID *float64,
	translation alloha.TranslationLink,
	data alloha.RawItem,
	season *int,
	episode *int,
	options Options,
) {
	url := text(translation.Iframe)
	if url == nil {
		return
	}

	*sources = append(*sources, sourceInput{
		provider:      ProviderAlloha,
		translationID: translationID,
		translation:   firstText(translation.Translation, translation.Name, data.Translation),
		season:        season,
		episode:       episode,
		quality:       firstText(translation.Quality, data.Quality),
		url:           withAllohaOptions(*url, Options{HideUI: options.HideUI}),
	})
}

func text(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := *value
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func firstText(values ...*string) *string {
	for _, value := range values {
		if result := text(value); result != nil {
			return result
		}
	}
	return nil
}

func positiveInt(value interface{ Positive() (float64, bool) }) *int {
	number, ok := value.Positive()
	if !ok {
		return nil
	}
	result := int(number)
	return &result
}

func parseIntPointer(value string) *int {
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return nil
	}
	return &parsed
}

func parseFloatPointer(value string) *float64 {
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return nil
	}
	return &parsed
}
