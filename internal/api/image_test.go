package api

import (
	"net/url"
	"testing"
)

func TestImageProxyAllowed(t *testing.T) {
	allowed := []string{
		"https://image.tmdb.org/t/p/w500/a.jpg",
		"https://cdnrrviubnyuntopbez5.svc.cdn.yandex.net/get-kinopoisk-image/1/2/600x900",
		"https://shikimori.io/uploads/poster/animes/1/a.jpeg",
		"https://i.mydramalist.com/abc.jpg",
		"https://image.openmoviedb.com/kinopoisk-images/1/2/3",
	}
	for _, raw := range allowed {
		target, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("parse %q: %v", raw, err)
		}
		if !imageProxyAllowed(target) {
			t.Errorf("%q should be allowed", raw)
		}
	}

	denied := []string{
		"http://image.tmdb.org/t/p/w500/a.jpg",
		"https://example.com/a.jpg",
		"https://image.tmdb.org.evil.example/a.jpg",
		"https://user:pass@image.tmdb.org/a.jpg",
		"file:///etc/passwd",
	}
	for _, raw := range denied {
		target, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("parse %q: %v", raw, err)
		}
		if imageProxyAllowed(target) {
			t.Errorf("%q should be forbidden", raw)
		}
	}
}
