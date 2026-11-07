package playback

import (
	"strings"
	"testing"
)

func str(value string) *string   { return &value }
func num(value float64) *float64 { return &value }
func intPtr(value int) *int      { return &value }

func TestBuilderGroupsSources(t *testing.T) {
	builder := NewBuilder()
	season, episode := 1, 2

	builder.Add(sourceInput{provider: ProviderKodik, translationID: num(1), translation: str("AniLibria"), translationType: str("voice"), season: &season, episode: &episode, quality: str("1080p"), url: "https://k/1"})
	builder.Add(sourceInput{provider: ProviderKodik, translationID: num(1), translation: str("AniLibria"), translationType: str("voice"), season: &season, episode: &episode, quality: str("720p"), url: "https://k/2"})
	builder.Add(sourceInput{provider: ProviderKodik, translationID: num(1), translation: str("AniLibria"), translationType: str("voice"), season: &season, episode: &episode, quality: str("1080p"), url: "https://k/1"})
	builder.Add(sourceInput{provider: ProviderAlloha, translation: str("AniLibria"), season: &season, episode: &episode, quality: str("1080p"), url: "https://a/1"})

	seasons := builder.Build()
	if len(seasons) != 1 || len(seasons[0].Episodes) != 1 {
		t.Fatalf("seasons = %+v", seasons)
	}

	translations := seasons[0].Episodes[0].Translations
	if len(translations) != 1 {
		t.Fatalf("translations = %+v", translations)
	}
	if len(translations[0].Qualities) != 2 {
		t.Fatalf("qualities = %+v", translations[0].Qualities)
	}
	if got := translations[0].Qualities[0].Quality; got == nil || *got != "1080p" {
		t.Errorf("top quality = %v, want 1080p", got)
	}
	if len(translations[0].Qualities[0].Providers) != 2 {
		t.Errorf("1080p providers = %+v, want kodik and alloha", translations[0].Qualities[0].Providers)
	}
}

func TestBuilderDropsDuplicateUrls(t *testing.T) {
	builder := NewBuilder()
	builder.Add(sourceInput{provider: ProviderAlloha, url: "https://a/1"})
	builder.Add(sourceInput{provider: ProviderAlloha, url: "https://a/1"})

	seasons := builder.Build()
	providers := seasons[0].Episodes[0].Translations[0].Qualities[0].Providers
	if len(providers) != 1 {
		t.Errorf("providers = %d, want 1", len(providers))
	}
}

func TestAllohaOptions(t *testing.T) {
	url := withAllohaOptions("//alloha.example/play/1", Options{HideUI: true, Autoplay: true, Start: num(42.7)})
	for _, fragment := range []string{"https://", "start=42", "autoplay=1", "hidden=season%2Cepisode%2Ctranslation"} {
		if !strings.Contains(url, fragment) {
			t.Errorf("url = %q, want %q", url, fragment)
		}
	}
}

func TestKodikOptions(t *testing.T) {
	hidden := withKodikOptions("//kodik.example/serial/1", Options{HideUI: true})
	for _, fragment := range []string{"translations=false", "only_season=true", "only_episode=true"} {
		if !strings.Contains(hidden, fragment) {
			t.Errorf("url = %q, want %q", hidden, fragment)
		}
	}

	if visible := withKodikOptions("//kodik.example/serial/1", Options{HideUI: false}); strings.Contains(visible, "translations=false") {
		t.Errorf("visible url = %q, must not hide ui", visible)
	}
}
