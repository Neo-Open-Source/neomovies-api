package playback

import (
	"sort"
	"strconv"
)

type qualityGroup struct {
	key        string
	quality    *string
	resolution string
	source     string
	providers  []ProviderSource
}

type translationGroup struct {
	name       *string
	kind       *string
	normalized string
	qualities  map[string]*qualityGroup
}

type episodeGroup struct {
	episode      *int
	translations []*translationGroup
}

type seasonGroup struct {
	season   *int
	episodes map[string]*episodeGroup
}

type Builder struct {
	seasons map[string]*seasonGroup
}

func NewBuilder() *Builder {
	return &Builder{seasons: map[string]*seasonGroup{}}
}

func (b *Builder) Add(input sourceInput) {
	if input.url == "" {
		return
	}

	sKey := nullableKey(input.season)
	season, ok := b.seasons[sKey]
	if !ok {
		season = &seasonGroup{season: input.season, episodes: map[string]*episodeGroup{}}
		b.seasons[sKey] = season
	}

	eKey := nullableKey(input.episode)
	episode, ok := season.episodes[eKey]
	if !ok {
		episode = &episodeGroup{episode: input.episode, translations: []*translationGroup{}}
		season.episodes[eKey] = episode
	}

	translation := translationStore(episode, input)
	quality := qualityStore(translation, input.quality)
	for _, provider := range quality.providers {
		if provider.URL == input.url {
			return
		}
	}
	quality.providers = append(quality.providers, ProviderSource{
		Provider: input.provider,
		Quality:  input.quality,
		URL:      input.url,
		Type:     "iframe",
	})
}

func (b *Builder) AddMany(inputs []sourceInput) {
	for _, input := range inputs {
		b.Add(input)
	}
}

func (b *Builder) Build() []Season {
	seasons := make([]*seasonGroup, 0, len(b.seasons))
	for _, season := range b.seasons {
		seasons = append(seasons, season)
	}
	sort.SliceStable(seasons, func(i, j int) bool {
		return nullableLess(seasons[i].season, seasons[j].season)
	})

	result := make([]Season, 0, len(seasons))
	for _, season := range seasons {
		episodes := make([]*episodeGroup, 0, len(season.episodes))
		for _, episode := range season.episodes {
			episodes = append(episodes, episode)
		}
		sort.SliceStable(episodes, func(i, j int) bool {
			return nullableLess(episodes[i].episode, episodes[j].episode)
		})

		items := make([]Episode, 0, len(episodes))
		for _, episode := range episodes {
			items = append(items, Episode{
				Episode:      episode.episode,
				Translations: sortTranslations(episode.translations),
			})
		}
		result = append(result, Season{Season: season.season, Episodes: items})
	}
	return result
}

func translationStore(episode *episodeGroup, input sourceInput) *translationGroup {
	normalized := normalizeTranslationName(input.translation)
	for _, translation := range episode.translations {
		if !translationTypesMatch(translation.kind, input.translationType) {
			continue
		}
		if normalized == "" {
			if translation.normalized == "" {
				return translation
			}
			continue
		}
		if translationNamesMatch(translation.normalized, normalized) {
			return translation
		}
	}

	translation := &translationGroup{
		name:       input.translation,
		kind:       input.translationType,
		normalized: normalized,
		qualities:  map[string]*qualityGroup{},
	}
	episode.translations = append(episode.translations, translation)
	return translation
}

func qualityStore(translation *translationGroup, quality *string) *qualityGroup {
	info := qualityInfoFor(quality)
	if existing, ok := translation.qualities[info.key]; ok {
		return existing
	}

	if info.source != nil {
		sameSource := []*qualityGroup{}
		for _, group := range translation.qualities {
			if group.source == info.source.key {
				sameSource = append(sameSource, group)
			}
		}

		var target *qualityGroup
		if info.resolution != "" {
			for _, group := range sameSource {
				if group.resolution == "" {
					target = group
					break
				}
			}
			if target == nil {
				for _, group := range sameSource {
					if group.resolution == info.resolution {
						target = group
						break
					}
				}
			}
		} else if len(sameSource) > 0 {
			target = sameSource[0]
			for _, group := range sameSource[1:] {
				if qualityRank(group.quality) > qualityRank(target.quality) {
					target = group
				}
			}
		}

		if target != nil {
			return target
		}
	}

	group := &qualityGroup{key: info.key, quality: canonicalQuality(quality), resolution: info.resolution}
	if info.source != nil {
		group.source = info.source.key
	}
	translation.qualities[info.key] = group
	return group
}

func sortTranslations(translations []*translationGroup) []Translation {
	sorted := append([]*translationGroup{}, translations...)
	sort.SliceStable(sorted, func(i, j int) bool {
		left, right := sorted[i], sorted[j]
		if left.name == nil || right.name == nil {
			return left.name != nil
		}
		return *left.name < *right.name
	})

	result := make([]Translation, 0, len(sorted))
	for _, translation := range sorted {
		qualities := make([]*qualityGroup, 0, len(translation.qualities))
		for _, quality := range translation.qualities {
			qualities = append(qualities, quality)
		}
		sort.SliceStable(qualities, func(i, j int) bool {
			left, right := qualities[i], qualities[j]
			if qualityRank(left.quality) != qualityRank(right.quality) {
				return qualityRank(left.quality) > qualityRank(right.quality)
			}
			return stringOrEmpty(left.quality) < stringOrEmpty(right.quality)
		})

		items := make([]Quality, 0, len(qualities))
		for _, quality := range qualities {
			items = append(items, Quality{Quality: quality.quality, Providers: quality.providers})
		}
		result = append(result, Translation{Name: translation.name, Type: translation.kind, Qualities: items})
	}
	return result
}

func nullableKey(value *int) string {
	if value == nil {
		return "none"
	}
	return strconv.Itoa(*value)
}

func nullableLess(a, b *int) bool {
	if a == b {
		return false
	}
	if a == nil {
		return false
	}
	if b == nil {
		return true
	}
	return *a < *b
}

func stringOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
