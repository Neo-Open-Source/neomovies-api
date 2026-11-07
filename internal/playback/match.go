package playback

import (
	"strings"
	"unicode"
)

var noiseTokens = map[string]bool{
	"4k": true, "1080p": true, "2160p": true, "360p": true, "480p": true, "720p": true,
	"channel": true, "fhd": true, "fullhd": true, "hd": true, "official": true,
	"ru": true, "rus": true, "studio": true, "tv": true, "рус": true,
}

type qualitySource struct {
	key   string
	label string
}

var qualitySources = []qualitySource{
	{"webdl", "WEB-DL"},
	{"webrip", "WEBRip"},
	{"hdtvrip", "HDTVRip"},
	{"hdtv", "HDTV"},
	{"bdrip", "BDRip"},
	{"brrip", "BRRip"},
	{"bluray", "BluRay"},
	{"dvdrip", "DVDRip"},
	{"hdrip", "HDRip"},
	{"satrip", "SATRip"},
	{"iptvrip", "IPTVrip"},
	{"tvrip", "TVRip"},
	{"iptv", "IPTV"},
	{"dvd", "DVD"},
	{"web", "WEB"},
	{"ts", "TS"},
	{"cam", "CAM"},
}

type resolution struct {
	values []string
	label  string
	rank   int
}

var resolutions = []resolution{
	{[]string{"2160p", "4k", "uhd"}, "2160p", 5},
	{[]string{"1080p", "fullhd", "fhd"}, "1080p", 4},
	{[]string{"720p", "hd"}, "720p", 3},
	{[]string{"480p"}, "480p", 2},
	{[]string{"360p"}, "360p", 1},
}

func normalizeBase(value string) string {
	var builder strings.Builder
	for _, symbol := range strings.ToLower(strings.ReplaceAll(value, "ё", "е")) {
		if unicode.IsLetter(symbol) || unicode.IsDigit(symbol) {
			builder.WriteRune(symbol)
			continue
		}
		builder.WriteByte(' ')
	}
	return strings.Join(strings.Fields(builder.String()), " ")
}

func compact(value string) string {
	return strings.Join(strings.Fields(value), "")
}

func levenshtein(a, b string) int {
	previous := make([]int, len(b)+1)
	for index := range previous {
		previous[index] = index
	}

	for i := 1; i <= len(a); i++ {
		current := make([]int, len(b)+1)
		current[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			current[j] = min(previous[j]+1, current[j-1]+1, previous[j-1]+cost)
		}
		previous = current
	}

	return previous[len(b)]
}

func detectResolution(normalized string) string {
	for _, item := range resolutions {
		for _, value := range item.values {
			if strings.Contains(" "+normalized+" ", " "+value+" ") {
				return item.label
			}
		}
	}
	return ""
}

func detectSource(normalized string) *qualitySource {
	value := compact(normalized)
	for index := range qualitySources {
		if strings.Contains(value, qualitySources[index].key) {
			return &qualitySources[index]
		}
	}
	return nil
}

type qualityInfo struct {
	resolution string
	source     *qualitySource
	key        string
}

func qualityInfoFor(quality *string) qualityInfo {
	normalized := ""
	if quality != nil {
		normalized = normalizeBase(*quality)
	}
	resolutionValue := detectResolution(normalized)
	source := detectSource(normalized)

	key := "text:" + compact(normalized)
	if resolutionValue != "" {
		key = "res:" + resolutionValue
	} else if source != nil {
		key = "src:" + source.key
	}

	return qualityInfo{resolution: resolutionValue, source: source, key: key}
}

func canonicalQuality(quality *string) *string {
	if quality == nil {
		return nil
	}
	normalized := normalizeBase(*quality)
	if normalized == "" {
		return nil
	}
	if resolutionValue := detectResolution(normalized); resolutionValue != "" {
		return &resolutionValue
	}
	if source := detectSource(normalized); source != nil {
		label := source.label
		return &label
	}
	trimmed := strings.TrimSpace(*quality)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func qualityRank(quality *string) int {
	if quality == nil {
		return 0
	}
	label := detectResolution(normalizeBase(*quality))
	for _, item := range resolutions {
		if item.label == label {
			return item.rank
		}
	}
	return 0
}

func normalizeTranslationName(name *string) string {
	if name == nil {
		return ""
	}
	tokens := []string{}
	for _, token := range strings.Fields(normalizeBase(*name)) {
		if token != "" && !noiseTokens[token] {
			tokens = append(tokens, token)
		}
	}
	return compact(strings.Join(tokens, " "))
}

func translationNamesMatch(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}

	shortest := min(len(a), len(b))
	if shortest < 4 {
		return false
	}
	longest := max(len(a), len(b))
	distance := levenshtein(a, b)
	threshold := 0.84
	if shortest <= 6 {
		threshold = 0.8
	}
	return 1-float64(distance)/float64(longest) >= threshold
}

func translationTypesMatch(a, b *string) bool {
	if a == nil || b == nil {
		return true
	}
	return normalizeBase(*a) == normalizeBase(*b)
}
