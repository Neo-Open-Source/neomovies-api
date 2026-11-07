package playback

import (
	"net/url"
	"strconv"
	"strings"
)

func absoluteURL(value string) string {
	if strings.HasPrefix(value, "//") {
		return "https:" + value
	}
	return value
}

func appendOptions(rawURL string, apply func(url.Values)) string {
	parsed, err := url.Parse(absoluteURL(rawURL))
	if err != nil {
		return rawURL
	}
	query := parsed.Query()
	apply(query)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

func withAllohaOptions(rawURL string, options Options) string {
	return appendOptions(rawURL, func(query url.Values) {
		if options.Start != nil && *options.Start > 0 {
			query.Set("start", strconv.Itoa(int(*options.Start)))
		}
		if options.HideUI {
			query.Set("hidden", "season,episode,translation")
		}
		if options.Autoplay {
			query.Set("autoplay", "1")
		}
	})
}

func withKodikOptions(rawURL string, options Options) string {
	return appendOptions(rawURL, func(query url.Values) {
		if !options.HideUI {
			return
		}
		query.Set("translations", "false")
		query.Set("only_season", "true")
		query.Set("only_episode", "true")
	})
}
