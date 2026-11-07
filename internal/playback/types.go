package playback

import "openruntimes/handler/internal/catalog"

type Provider string

const (
	ProviderAlloha Provider = "alloha"
	ProviderKodik  Provider = "kodik"
)

type ProviderSource struct {
	Provider Provider `json:"provider"`
	Quality  *string  `json:"quality"`
	URL      string   `json:"url"`
	Type     string   `json:"type"`
}

type Quality struct {
	Quality   *string          `json:"quality"`
	Providers []ProviderSource `json:"providers"`
}

type Translation struct {
	Name      *string   `json:"name"`
	Type      *string   `json:"type"`
	Qualities []Quality `json:"qualities"`
}

type Episode struct {
	Episode      *int          `json:"episode"`
	Translations []Translation `json:"translations"`
}

type Season struct {
	Season   *int      `json:"season"`
	Episodes []Episode `json:"episodes"`
}

type IDs struct {
	KPID        *float64 `json:"kpId"`
	IMDBID      *string  `json:"imdbId"`
	TMDBID      *float64 `json:"tmdbId"`
	ShikimoriID *float64 `json:"shikimoriId"`
}

type Media struct {
	Kind    *catalog.Kind `json:"kind"`
	IDs     IDs           `json:"ids"`
	Seasons []Season      `json:"seasons"`
}

type Request struct {
	KPID        *float64
	TMDBID      *float64
	IMDBID      *string
	ShikimoriID *float64
	Type        *string
	HideUI      bool
}

type Options struct {
	HideUI   bool
	Autoplay bool
	Start    *float64
}

type sourceInput struct {
	provider        Provider
	translationID   *float64
	translation     *string
	translationType *string
	season          *int
	episode         *int
	quality         *string
	url             string
}
