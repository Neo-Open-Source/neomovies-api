package playback

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"golang.org/x/sync/errgroup"

	"openruntimes/handler/internal/cache"
	"openruntimes/handler/internal/catalog"
	"openruntimes/handler/internal/platform/jsonx"
	"openruntimes/handler/internal/provider/alloha"
	"openruntimes/handler/internal/provider/kodik"
)

const memoryTTL = 2 * time.Minute

type Service struct {
	alloha *alloha.Client
	kodik  *kodik.Client
	memory *cache.Memory[Media]
}

func New(allohaClient *alloha.Client, kodikClient *kodik.Client) *Service {
	return &Service{
		alloha: allohaClient,
		kodik:  kodikClient,
		memory: cache.NewMemory[Media](memoryTTL, 500),
	}
}

type kodikCandidate struct {
	idType string
	id     string
}

func numberKey(value *float64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatFloat(*value, 'f', -1, 64)
}

func textKey(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func (s *Service) Media(ctx context.Context, request Request) (Media, error) {
	if request.KPID == nil && request.TMDBID == nil && request.IMDBID == nil && request.ShikimoriID == nil {
		return Media{}, errors.New("provide kp, tmdb, imdb or shikimori")
	}

	cacheKey := fmt.Sprintf("%s|%s|%s|%s|%s|%v",
		numberKey(request.KPID), numberKey(request.TMDBID), textKey(request.IMDBID),
		numberKey(request.ShikimoriID), textKey(request.Type), request.HideUI)
	if cached, ok := s.memory.Get(cacheKey); ok {
		return cached, nil
	}

	var detail *alloha.RawItem
	var initialPlaylist *kodik.Playlist

	group, groupCtx := errgroup.WithContext(ctx)
	group.Go(func() error {
		item, err := s.alloha.Detail(groupCtx, alloha.DetailParams{
			KPID:   request.KPID,
			TMDBID: request.TMDBID,
			IMDBID: request.IMDBID,
		})
		if err == nil {
			detail = item
		}
		return nil
	})
	group.Go(func() error {
		playlist, err := s.loadKodik(groupCtx, initialCandidates(request))
		if err == nil {
			initialPlaylist = playlist
		}
		return nil
	})
	_ = group.Wait()

	detailKind, countries := detailMediaKind(detail)
	kpID := firstNumber(request.KPID, detailKPID(detail))
	imdbID := firstText(request.IMDBID, detailIMDBID(detail))
	tmdbID := firstNumber(request.TMDBID, detailTMDBID(detail))

	candidates := candidatesFor(request, kpID, imdbID)
	playlist := initialPlaylist
	if playlist == nil && len(candidates) > 0 {
		playlist, _ = s.loadKodik(ctx, candidates)
	}

	var kodikKind *catalog.Kind
	var firstResult *kodik.PlaylistResult
	if playlist != nil && len(playlist.Results) > 0 {
		firstResult = &playlist.Results[0]
		kind := catalog.KodikKind(&firstResult.Type, countries)
		kodikKind = &kind
	}

	if detail == nil && firstResult != nil {
		detail = s.enrichFromKodik(ctx, firstResult)
	}

	kind := resolveKind(detailKind, kodikKind, request.Type)

	var shikimoriID *float64
	if kind != nil && *kind == catalog.KindAnime {
		shikimoriID = request.ShikimoriID
		if shikimoriID == nil && firstResult != nil {
			shikimoriID = firstResult.ShikimoriID
		}
	}

	options := Options{HideUI: request.HideUI}
	builder := NewBuilder()
	animeFirst := kind != nil && *kind == catalog.KindAnime

	if animeFirst {
		if playlist != nil {
			builder.AddMany(collectKodikSources(playlist, options))
		}
		if detail != nil {
			builder.AddMany(collectAllohaSources(*detail, options))
		}
	} else {
		if detail != nil {
			builder.AddMany(collectAllohaSources(*detail, options))
		}
		if playlist != nil {
			builder.AddMany(collectKodikSources(playlist, options))
		}
	}

	media := Media{
		Kind: kind,
		IDs: IDs{
			KPID:        kpID,
			IMDBID:      imdbID,
			TMDBID:      tmdbID,
			ShikimoriID: shikimoriID,
		},
		Seasons: builder.Build(),
	}
	s.memory.Set(cacheKey, media)
	return media, nil
}

func (s *Service) enrichFromKodik(ctx context.Context, result *kodik.PlaylistResult) *alloha.RawItem {
	if result.KinopoiskID == nil && result.IMDBID == nil {
		return nil
	}
	item, err := s.alloha.Detail(ctx, alloha.DetailParams{KPID: result.KinopoiskID, IMDBID: result.IMDBID})
	if err != nil {
		return nil
	}
	return item
}

func (s *Service) loadKodik(ctx context.Context, candidates []kodikCandidate) (*kodik.Playlist, error) {
	for _, candidate := range candidates {
		playlist, err := s.kodik.Playlist(ctx, candidate.idType, candidate.id)
		if err != nil {
			continue
		}
		if len(playlist.Results) > 0 {
			return playlist, nil
		}
	}
	return nil, nil
}

func initialCandidates(request Request) []kodikCandidate {
	candidates := []kodikCandidate{}
	if request.ShikimoriID != nil {
		candidates = append(candidates, kodikCandidate{"shikimori_id", jsonx.Format(*request.ShikimoriID)})
	}
	if request.KPID != nil {
		candidates = append(candidates, kodikCandidate{"kinopoisk_id", jsonx.Format(*request.KPID)})
	}
	if request.IMDBID != nil && *request.IMDBID != "" {
		candidates = append(candidates, kodikCandidate{"imdb_id", *request.IMDBID})
	}
	return candidates
}

func candidatesFor(request Request, kpID *float64, imdbID *string) []kodikCandidate {
	candidates := []kodikCandidate{}
	if request.ShikimoriID != nil {
		candidates = append(candidates, kodikCandidate{"shikimori_id", jsonx.Format(*request.ShikimoriID)})
	}
	if kpID != nil {
		candidates = append(candidates, kodikCandidate{"kinopoisk_id", jsonx.Format(*kpID)})
	}
	if imdbID != nil && *imdbID != "" {
		candidates = append(candidates, kodikCandidate{"imdb_id", *imdbID})
	}
	return candidates
}

func detailMediaKind(detail *alloha.RawItem) (*catalog.Kind, []string) {
	if detail == nil {
		return nil, nil
	}

	countries := catalog.CanonicalCountries(textList(detail.Country))
	category := allohaCategory(detail)
	kind := catalog.AllohaKind(category, countries)
	return &kind, countries
}

func allohaCategory(detail *alloha.RawItem) *float64 {
	if detail.CategoryID.OK {
		return jsonx.Ptr(detail.CategoryID.Value)
	}
	if detail.Category.OK {
		return jsonx.Ptr(detail.Category.Value)
	}
	return nil
}

func resolveKind(detailKind, kodikKind *catalog.Kind, fallback *string) *catalog.Kind {
	if isKind(detailKind, catalog.KindAnime) || isKind(kodikKind, catalog.KindAnime) {
		kind := catalog.KindAnime
		return &kind
	}
	if isKind(detailKind, catalog.KindDorama) || isKind(kodikKind, catalog.KindDorama) {
		kind := catalog.KindDorama
		return &kind
	}
	if detailKind != nil {
		return detailKind
	}
	if kodikKind != nil {
		return kodikKind
	}
	if fallback != nil {
		switch *fallback {
		case "movie":
			kind := catalog.KindMovie
			return &kind
		case "tv":
			kind := catalog.KindTV
			return &kind
		}
	}
	return nil
}

func isKind(kind *catalog.Kind, target catalog.Kind) bool {
	return kind != nil && *kind == target
}

func detailKPID(detail *alloha.RawItem) *float64 {
	if detail == nil {
		return nil
	}
	if value, ok := detail.KinopoiskID.Positive(); ok {
		return &value
	}
	return nil
}

func detailIMDBID(detail *alloha.RawItem) *string {
	if detail == nil {
		return nil
	}
	return detail.IMDBID
}

func detailTMDBID(detail *alloha.RawItem) *float64 {
	if detail == nil {
		return nil
	}
	if value, ok := detail.TMDBID.Positive(); ok {
		return &value
	}
	return nil
}

func firstNumber(values ...*float64) *float64 {
	for _, value := range values {
		if value != nil {
			return value
		}
	}
	return nil
}

func textList(value *string) []string {
	if value == nil {
		return nil
	}
	return []string{*value}
}
