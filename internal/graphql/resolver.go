package graphql

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"openruntimes/handler/internal/calendar"
	"openruntimes/handler/internal/catalog"
	"openruntimes/handler/internal/media"
	"openruntimes/handler/internal/pages"
	"openruntimes/handler/internal/playback"
)

type Resolver struct {
	CatalogService  *catalog.Service
	Pages           *pages.Reader
	MediaService    *media.Service
	PlaybackService *playback.Service
	CalendarService *calendar.Service
}

type listPagePayload struct {
	Kind         string         `json:"kind"`
	List         string         `json:"list"`
	Page         int            `json:"page"`
	TotalPages   int            `json:"totalPages"`
	TotalResults int            `json:"totalResults"`
	GeneratedAt  *string        `json:"generatedAt"`
	Items        []catalog.Card `json:"items"`
}

func (r *Resolver) Search(ctx context.Context, args struct {
	Q      *string `graphql:"q"`
	Kind   *string `graphql:"kind"`
	Genre  *string `graphql:"genre"`
	Tag    *string `graphql:"tag"`
	Studio *string `graphql:"studio"`
	Page   *int32  `graphql:"page"`
	Limit  *int32  `graphql:"limit"`
}) (*searchResult, error) {
	kind, err := parseKind(args.Kind)
	if err != nil {
		return nil, err
	}

	query := ""
	if args.Q != nil {
		query = *args.Q
	}
	genre, tag, studio := textValue(args.Genre), textValue(args.Tag), textValue(args.Studio)

	if query == "" && (genre != "" || tag != "" || studio != "") {
		target := catalog.KindMovie
		if kind != nil {
			target = *kind
		}
		result, err := r.CatalogService.Discover(ctx, catalog.DiscoverParams{
			Kind: target, List: catalog.ListPopular, Genre: genre, Tag: tag, Studio: studio,
			Page: intValue(args.Page), Limit: intValue(args.Limit),
		})
		if err != nil {
			return nil, err
		}
		return toSearchResult(result), nil
	}

	result, err := r.CatalogService.SearchIndex(ctx, catalog.SearchParams{
		Query:  query,
		Kind:   kind,
		Genre:  genre,
		Tag:    tag,
		Studio: studio,
		Page:   intValue(args.Page),
		Limit:  intValue(args.Limit),
	})
	if err != nil {
		return nil, err
	}

	items := make([]*card, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, toCard(item))
	}
	return toSearchResult(result), nil
}

func toSearchResult(result *catalog.SearchResult) *searchResult {
	items := make([]*card, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, toCard(item))
	}
	return &searchResult{
		Items:        items,
		Page:         int32(result.Page),
		TotalPages:   int32(result.TotalPages),
		TotalResults: int32(result.TotalResults),
	}
}

func textValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func (r *Resolver) Lists(ctx context.Context, args struct {
	Kind   string  `graphql:"kind"`
	List   string  `graphql:"list"`
	Page   *int32  `graphql:"page"`
	Genre  *string `graphql:"genre"`
	Tag    *string `graphql:"tag"`
	Studio *string `graphql:"studio"`
}) (*cardPage, error) {
	kind, err := parseKind(&args.Kind)
	if err != nil || kind == nil {
		return nil, fmt.Errorf("unknown kind %q", args.Kind)
	}
	if !catalog.IsList(args.List) {
		return nil, fmt.Errorf("unknown list %q", args.List)
	}

	page := max(int(intValue(args.Page)), 1)
	genre, tag, studio := textValue(args.Genre), textValue(args.Tag), textValue(args.Studio)
	if genre != "" || tag != "" || studio != "" {
		result, err := r.CatalogService.Discover(ctx, catalog.DiscoverParams{
			Kind: *kind, List: args.List, Genre: genre, Tag: tag, Studio: studio, Page: page,
		})
		if err != nil {
			return nil, err
		}
		items := make([]*card, 0, len(result.Items))
		for _, item := range result.Items {
			if !catalog.IsFeedCard(item) || !item.Available {
				continue
			}
			items = append(items, toCard(item))
		}
		return &cardPage{
			Kind: string(*kind), List: args.List, Page: int32(result.Page),
			TotalPages: int32(result.TotalPages), TotalResults: int32(result.TotalResults),
			Items: items,
		}, nil
	}
	payload, ok, err := r.Pages.Get(ctx, fmt.Sprintf("%s:%s:%d", *kind, args.List, page))
	if err != nil {
		return nil, err
	}
	if !ok {
		return &cardPage{Kind: string(*kind), List: args.List, Page: int32(page), Items: []*card{}}, nil
	}

	var stored listPagePayload
	if err := json.Unmarshal(payload, &stored); err != nil {
		return nil, err
	}

	items := make([]*card, 0, len(stored.Items))
	for _, item := range stored.Items {
		if !catalog.IsFeedCard(item) || !item.Available {
			continue
		}
		items = append(items, toCard(item))
	}
	storedPage := stored.Page
	if storedPage == 0 {
		storedPage = page
	}
	return &cardPage{
		Kind:         stored.Kind,
		List:         stored.List,
		Page:         int32(storedPage),
		TotalPages:   int32(stored.TotalPages),
		TotalResults: int32(stored.TotalResults),
		GeneratedAt:  stored.GeneratedAt,
		Items:        items,
	}, nil
}

func (r *Resolver) Media(ctx context.Context, args struct {
	Type string  `graphql:"type"`
	ID   float64 `graphql:"id"`
}) (*mediaItem, error) {
	if args.Type != "movie" && args.Type != "tv" {
		return nil, errors.New("type must be movie or tv")
	}

	item, err := r.MediaService.Detail(ctx, args.Type, args.ID)
	if err != nil {
		return nil, err
	}
	return toMedia(item), nil
}

func (r *Resolver) MediaByKey(ctx context.Context, args struct {
	Key string `graphql:"key"`
}) (*mediaItem, error) {
	item, err := r.MediaService.DetailByKey(ctx, args.Key)
	if err != nil {
		return nil, err
	}
	return toMedia(item), nil
}

func (r *Resolver) CreditsByKey(ctx context.Context, args struct {
	Key string `graphql:"key"`
}) (*credits, error) {
	raw, err := r.MediaService.CreditsByKey(ctx, args.Key)
	if err != nil {
		return nil, err
	}
	return toCredits(raw), nil
}

func (r *Resolver) CharactersByKey(ctx context.Context, args struct {
	Key string `graphql:"key"`
}) ([]*mediaCharacter, error) {
	raw, err := r.MediaService.CharactersByKey(ctx, args.Key)
	if err != nil {
		return nil, err
	}
	return toCharacters(raw), nil
}

func (r *Resolver) Playback(ctx context.Context, args struct {
	KP        *float64 `graphql:"kp"`
	TMDB      *float64 `graphql:"tmdb"`
	IMDB      *string  `graphql:"imdb"`
	Shikimori *float64 `graphql:"shikimori"`
	Type      *string  `graphql:"type"`
}) (*playbackMedia, error) {
	if args.KP == nil && args.TMDB == nil && args.IMDB == nil && args.Shikimori == nil {
		return nil, errors.New("provide kp, tmdb, imdb or shikimori")
	}
	if args.Type != nil && *args.Type != "movie" && *args.Type != "tv" {
		return nil, errors.New("type must be movie or tv")
	}

	item, err := r.PlaybackService.Media(ctx, playback.Request{
		KPID:        args.KP,
		TMDBID:      args.TMDB,
		IMDBID:      args.IMDB,
		ShikimoriID: args.Shikimori,
		Type:        args.Type,
	})
	if err != nil {
		return nil, err
	}
	return toPlayback(item), nil
}

func (r *Resolver) Calendar(ctx context.Context, args struct {
	Kind  *string `graphql:"kind"`
	From  *string `graphql:"from"`
	To    *string `graphql:"to"`
	Page  *int32  `graphql:"page"`
	Limit *int32  `graphql:"limit"`
}) (*calendarResult, error) {
	kind := ""
	if args.Kind != nil {
		kind = *args.Kind
	}
	if kind != "" && kind != "anime" && kind != "dorama" && kind != "movie" && kind != "tv" {
		return nil, fmt.Errorf("unknown kind %q", kind)
	}

	result, err := r.CalendarService.Get(ctx, calendar.Query{
		Kind:  kind,
		From:  args.From,
		To:    args.To,
		Page:  intValue(args.Page),
		Limit: intValue(args.Limit),
	})
	if err != nil {
		return nil, err
	}
	return toCalendar(result), nil
}

func (r *Resolver) Collections(ctx context.Context) ([]collection, error) {
	items, err := r.MediaService.Collections(ctx)
	if err != nil {
		return nil, err
	}

	collections := make([]collection, 0, len(items))
	for _, item := range items {
		collections = append(collections, toCollection(item))
	}
	return collections, nil
}

func (r *Resolver) Collection(ctx context.Context, args struct {
	Slug string `graphql:"slug"`
	Page *int32 `graphql:"page"`
}) (*collectionPage, error) {
	page := max(int(intValue(args.Page)), 1)
	result, err := r.MediaService.Collection(ctx, args.Slug, page, false)
	if err != nil {
		return nil, err
	}
	return toCollectionPage(result), nil
}

func (r *Resolver) Credits(ctx context.Context, args struct {
	Type string  `graphql:"type"`
	ID   float64 `graphql:"id"`
}) (*credits, error) {
	if args.Type != "movie" && args.Type != "tv" {
		return nil, errors.New("type must be movie or tv")
	}
	raw, err := r.MediaService.Credits(ctx, args.Type, args.ID)
	if err != nil {
		return nil, err
	}
	return toCredits(raw), nil
}

func (r *Resolver) Person(ctx context.Context, args struct {
	ID float64 `graphql:"id"`
}) (*person, error) {
	item, err := r.MediaService.Person(ctx, args.ID)
	if err != nil {
		return nil, err
	}
	return &person{
		TMDBID: item.TMDBID, Name: item.Name, Profile: item.Profile,
		Profiles: item.Profiles, Department: item.Department,
	}, nil
}

func (r *Resolver) PersonCredits(ctx context.Context, args struct {
	ID    float64 `graphql:"id"`
	Page  *int32  `graphql:"page"`
	Limit *int32  `graphql:"limit"`
}) (*personFilmography, error) {
	raw, err := r.MediaService.PersonCredits(ctx, args.ID, intValue(args.Page), intValue(args.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]personCredit, 0, len(raw.Items))
	for _, item := range raw.Items {
		items = append(items, personCredit{
			TMDBID: item.TMDBID, MediaType: item.MediaType, Title: item.Title,
			OriginalTitle: item.OriginalTitle, Overview: item.Overview, Poster: item.Poster,
			ReleaseDate: item.ReleaseDate, VoteAverage: item.VoteAverage,
			VoteCount: item.VoteCount, Popularity: item.Popularity,
			Role: item.Role, CreditType: item.CreditType,
		})
	}
	return &personFilmography{
		Items: items, Page: int32(raw.Page), TotalPages: int32(raw.TotalPages),
		TotalResults: int32(raw.TotalResults),
	}, nil
}

func (r *Resolver) Similar(ctx context.Context, args mediaListArgs) (*mediaList, error) {
	list, err := r.MediaService.Similar(ctx, args.Type, args.ID, intValue(args.Page), boolValue(args.Resolve))
	if err != nil {
		return nil, err
	}
	return toMediaList(list), nil
}

func (r *Resolver) Recommendations(ctx context.Context, args mediaListArgs) (*mediaList, error) {
	list, err := r.MediaService.Recommendations(ctx, args.Type, args.ID, intValue(args.Page), boolValue(args.Resolve))
	if err != nil {
		return nil, err
	}
	return toMediaList(list), nil
}

func (r *Resolver) RelatedCast(ctx context.Context, args mediaListArgs) (*mediaList, error) {
	list, err := r.MediaService.RelatedByCast(ctx, args.Type, args.ID, intValue(args.Page), boolValue(args.Resolve))
	if err != nil {
		return nil, err
	}
	return toMediaList(list), nil
}

func (r *Resolver) RelatedStudio(ctx context.Context, args mediaListArgs) (*mediaList, error) {
	list, err := r.MediaService.RelatedByStudio(ctx, args.Type, args.ID, intValue(args.Page), boolValue(args.Resolve))
	if err != nil {
		return nil, err
	}
	return toMediaList(list), nil
}

type mediaListArgs struct {
	Type    string  `graphql:"type"`
	ID      float64 `graphql:"id"`
	Page    *int32  `graphql:"page"`
	Resolve *bool   `graphql:"resolve"`
}

func (r *Resolver) Season(ctx context.Context, args struct {
	TVId   float64 `graphql:"tvId"`
	Season int32   `graphql:"season"`
}) (*seasonDetails, error) {
	raw, err := r.MediaService.Season(ctx, args.TVId, int(args.Season))
	if err != nil {
		return nil, err
	}
	out := &seasonDetails{
		SeasonNumber: int32(raw.SeasonNumber), Name: raw.Name, Overview: raw.Overview,
		AirDate: raw.AirDate, Poster: raw.Poster,
	}
	out.Episodes = make([]episodeItem, 0, len(raw.Episodes))
	for _, episode := range raw.Episodes {
		out.Episodes = append(out.Episodes, toEpisode(episode))
	}
	return out, nil
}

func (r *Resolver) Episode(ctx context.Context, args struct {
	TVId    float64 `graphql:"tvId"`
	Season  int32   `graphql:"season"`
	Episode int32   `graphql:"episode"`
}) (*episodeItem, error) {
	raw, err := r.MediaService.Episode(ctx, args.TVId, int(args.Season), int(args.Episode))
	if err != nil {
		return nil, err
	}
	item := toEpisode(raw)
	return &item, nil
}

func toEpisode(raw media.EpisodeInfo) episodeItem {
	return episodeItem{
		EpisodeNumber: int32(raw.EpisodeNumber), Name: raw.Name, Overview: raw.Overview,
		AirDate: raw.AirDate, Still: raw.Still, VoteAverage: raw.VoteAverage,
		VoteCount: raw.VoteCount, Runtime: raw.Runtime,
	}
}

func toMediaList(list media.List) *mediaList {
	items := make([]mediaListItem, 0, len(list.Items))
	for _, item := range list.Items {
		items = append(items, mediaListItem{
			MediaType: item.MediaType, TMDBID: item.TMDBID, Title: item.Title,
			OriginalTitle: item.OriginalTitle, Overview: item.Overview, Poster: item.Poster,
			Backdrop: item.Backdrop, ReleaseDate: item.ReleaseDate,
			VoteAverage: item.VoteAverage, VoteCount: item.VoteCount, Popularity: item.Popularity,
			Available: item.Available, CatalogKey: item.CatalogKey,
		})
	}
	return &mediaList{
		Items: items, Page: int32(list.Page), TotalPages: int32(list.TotalPages),
		TotalResults: int32(list.TotalResults), Label: list.Label,
	}
}

func boolValue(value *bool) bool {
	return value != nil && *value
}
