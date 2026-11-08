package api

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	imageProxyCacheControl = "public, max-age=86400, s-maxage=31536000, stale-while-revalidate=604800"
	imageProxyTimeout      = 4 * time.Second
	imageProxyLimit        = 20 << 20
	imageProxyUserAgent    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"
)

func imageReferer(host string) string {
	switch {
	case strings.Contains(host, "mydramalist"):
		return "https://mydramalist.com/"
	case strings.Contains(host, "shikimori"):
		return "https://shikimori.io/"
	case strings.Contains(host, "yandex.net"), host == "image.openmoviedb.com":
		return "https://www.kinopoisk.ru/"
	case strings.Contains(host, "tmdb.org"):
		return "https://www.themoviedb.org/"
	}
	return ""
}

var imageProxyHosts = map[string]bool{
	"image.tmdb.org":        true,
	"shikimori.io":          true,
	"shikimori.one":         true,
	"i.mydramalist.com":     true,
	"image.openmoviedb.com": true,
}

var imageProxySuffixes = []string{".yandex.net", ".tmdb.org", ".shikimori.io", ".shikimori.one"}

var imageProxyClient = &http.Client{
	Timeout: imageProxyTimeout,
	CheckRedirect: func(request *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		if !imageProxyAllowed(request.URL) {
			return errors.New("redirect to a forbidden host")
		}
		return nil
	},
}

func (s *server) image(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimSpace(r.URL.Query().Get("url"))
	if raw == "" {
		s.fail(w, badRequest("url is required"))
		return
	}

	target, err := url.Parse(raw)
	if err != nil || !imageProxyAllowed(target) {
		s.fail(w, badRequest("url must be an https image URL from an allowed host"))
		return
	}

	request, err := http.NewRequestWithContext(r.Context(), http.MethodGet, target.String(), nil)
	if err != nil {
		s.fail(w, badRequest("invalid url"))
		return
	}
	request.Header.Set("Accept", "image/avif,image/webp,image/*,*/*;q=0.8")
	request.Header.Set("Accept-Language", "ru-RU,ru;q=0.9,en;q=0.8")
	request.Header.Set("User-Agent", imageProxyUserAgent)
	if referer := imageReferer(target.Hostname()); referer != "" {
		request.Header.Set("Referer", referer)
	}

	response, err := imageProxyClient.Do(request)
	if err != nil {
		s.fail(w, appError{status: http.StatusBadGateway, message: "Image upstream unavailable"})
		return
	}
	defer response.Body.Close()

	final, err := url.Parse(response.Request.URL.String())
	if err != nil || !imageProxyAllowed(final) {
		s.fail(w, badRequest("url redirected to a forbidden host"))
		return
	}
	contentType := response.Header.Get("Content-Type")
	if response.StatusCode != http.StatusOK || !strings.HasPrefix(contentType, "image/") {
		s.logger.Warn("image upstream rejected", "host", target.Hostname(), "status", response.StatusCode, "contentType", contentType)
		s.fail(w, appError{status: http.StatusBadGateway, message: "Upstream did not return an image"})
		return
	}

	w.Header().Set("Cache-Control", imageProxyCacheControl)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if length := response.Header.Get("Content-Length"); length != "" {
		w.Header().Set("Content-Length", length)
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, io.LimitReader(response.Body, imageProxyLimit))
}

func imageProxyAllowed(target *url.URL) bool {
	if target.Scheme != "https" || target.Host == "" || target.User != nil {
		return false
	}
	host := strings.ToLower(target.Hostname())
	if imageProxyHosts[host] {
		return true
	}
	for _, suffix := range imageProxySuffixes {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}
