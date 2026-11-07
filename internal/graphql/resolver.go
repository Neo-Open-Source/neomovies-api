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
		items = append(items, toCard(item))
	}
	return &cardPage{
		Kind:         stored.Kind,
		List:         stored.List,
		Page:         int32(stored.Page),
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
