package api

import (
	"reflect"

	"github.com/getkin/kin-openapi/openapi3"

	"openruntimes/handler/internal/account"
	"openruntimes/handler/internal/calendar"
	"openruntimes/handler/internal/catalog"
	"openruntimes/handler/internal/media"
	"openruntimes/handler/internal/playback"
)

type loginResult struct {
	URL string `json:"url"`
}

type refreshBody struct {
	RefreshToken string `json:"refreshToken"`
}

type logoutBody struct {
	RefreshToken string `json:"refreshToken"`
	All          bool   `json:"all"`
}

type loggedOutResult struct {
	LoggedOut bool `json:"loggedOut"`
}

type deletedResult struct {
	Deleted bool `json:"deleted"`
}

type removedResult struct {
	Removed bool `json:"removed"`
}

type postBody struct {
	Body     string `json:"body"`
	ImageURL string `json:"imageUrl"`
}

type favoriteBody struct {
	Title    string `json:"title"`
	Image    string `json:"image"`
	Subtitle string `json:"subtitle"`
}

type uploadBody struct {
	ContentType string `json:"contentType"`
}

type uploadResult struct {
	UploadURL string `json:"uploadUrl"`
	PublicURL string `json:"publicUrl"`
	Key       string `json:"key"`
	ExpiresIn int    `json:"expiresIn"`
}

type graphqlBody struct {
	Query         string         `json:"query"`
	OperationName *string        `json:"operationName"`
	Variables     map[string]any `json:"variables"`
}

type graphqlError struct {
	Message string `json:"message"`
}

type graphqlResult struct {
	Data   any            `json:"data"`
	Errors []graphqlError `json:"errors,omitempty"`
}

const (
	movieOrTV = "movie or tv"
)

func kindParam(in string) openAPIParam {
	return openAPIParam{
		Name:        "kind",
		In:          in,
		Description: "Content kind",
		Required:    in == "path",
		Schema:      openapi3.NewStringSchema().WithEnum("movie", "tv", "anime", "dorama"),
	}
}

func textParam(name, in, description string, required bool) openAPIParam {
	return openAPIParam{Name: name, In: in, Description: description, Required: required, Schema: openapi3.NewStringSchema()}
}

func intParam(name, description string) openAPIParam {
	return openAPIParam{Name: name, In: "query", Description: description, Schema: openapi3.NewIntegerSchema().WithMin(1)}
}

func enumParam(name, description string, values ...string) openAPIParam {
	return openAPIParam{Name: name, In: "query", Description: description, Schema: enumSchema(values...)}
}

func enumSchema(values ...string) *openapi3.Schema {
	options := make([]any, 0, len(values))
	for _, value := range values {
		options = append(options, value)
	}
	return openapi3.NewStringSchema().WithEnum(options...)
}

func flagParam(name, description string) openAPIParam {
	return openAPIParam{Name: name, In: "query", Description: description, Schema: enumSchema("1", "true", "0", "false")}
}

func contentOperations() []openAPIOperation {
	mediaPath := "/api/v1/media/{type}/{id}"

	return []openAPIOperation{
		{
			ID: "rootHealth", Method: "GET", Path: "/", Tag: "System",
			Summary: "Service health (root)", Response: nil,
		},
		{
			ID: "health", Method: "GET", Path: "/api/v1/health", Tag: "System",
			Summary: "Service health", Response: nil,
		},
		{
			ID: "openapi", Method: "GET", Path: "/openapi.json", Tag: "System",
			Summary: "This OpenAPI document", Response: nil,
		},
		{
			ID: "image", Method: "GET", Path: "/api/v1/image", Tag: "System",
			Summary: "Proxy external poster and profile images",
			Description: "Fetches an image from an allowed media CDN and serves it from the API domain. " +
				"Only https URLs on known hosts are accepted.",
			Params:   []openAPIParam{textParam("url", "query", "Absolute image URL from an allowed host", true)},
			Binary:   true,
			Response: nil,
		},
		{
			ID: "graphql", Method: "POST", Path: "/api/v1/graphql", Tag: "System",
			Summary:     "GraphQL endpoint",
			Description: "POST { query, operationName, variables }. The schema lives in internal/graphql/schema.gql.",
			Body:        graphqlBody{}, Response: graphqlResult{},
		},
		{
			ID: "graphqlGet", Method: "GET", Path: "/api/v1/graphql", Tag: "System",
			Summary: "GraphQL accepts POST only; GET answers 405", Response: graphqlResult{},
		},
		{
			ID: "browse", Method: "GET", Path: "/api/v1/catalog/browse", Tag: "Catalog",
			Summary:  "Recent catalog pages",
			Params:   []openAPIParam{textParam("cursor", "query", "Opaque cursor from the previous page", false), enumParam("sort", "Browse ordering", "recent"), kindParam("query")},
			Response: catalog.BrowsePage{},
		},
		{
			ID: "search", Method: "GET", Path: "/api/v1/catalog/search", Tag: "Catalog",
			Summary: "Search titles",
			Description: "Searches the precomputed FTS index in tens of milliseconds. " +
				"`deep=1` federates every provider live (3-7 s) and must not be the default.",
			Params: []openAPIParam{
				textParam("q", "query", "Query string; may be empty when genre or tag is provided", false),
				kindParam("query"),
				textParam("genre", "query", "Genre name or TMDB id (popular discover when q is empty)", false),
				textParam("tag", "query", "TMDB keyword/tag name", false),
				intParam("page", "Page number"),
				intParam("limit", "Page size (max 50)"),
				flagParam("deep", "Live federation instead of the index"),
			},
			Response: catalog.SearchResult{},
		},
		{
			ID: "lists", Method: "GET", Path: "/api/v1/catalog/lists/{kind}/{list}", Tag: "Catalog",
			Summary: "Precomputed popular and top feeds",
			Params: []openAPIParam{
				kindParam("path"),
				{Name: "list", In: "path", Description: "Feed list", Required: true, Schema: enumSchema("popular", "top")},
				intParam("page", "Page number"),
				textParam("genre", "query", "Genre name or TMDB id (switches the page to live discover)", false),
				textParam("tag", "query", "TMDB keyword/tag name", false),
				textParam("studio", "query", "Studio name: Shikimori studio for anime, TMDB company/network otherwise", false),
			},
			Response: listPagePayload{},
		},
		{
			ID: "playerMedia", Method: "GET", Path: "/api/v1/player/media", Tag: "Playback",
			Summary: "Unified playback sources",
			Description: "Merges Kodik and Alloha into seasons → episodes → translations → qualities. " +
				"Provide at least one of kp, tmdb, imdb, shikimori.",
			Params: []openAPIParam{
				{Name: "kp", In: "query", Description: "Kinopoisk id", Schema: openapi3.NewFloat64Schema()},
				{Name: "tmdb", In: "query", Description: "TMDB id", Schema: openapi3.NewFloat64Schema()},
				textParam("imdb", "query", "IMDb id", false),
				{Name: "shikimori", In: "query", Description: "Shikimori id", Schema: openapi3.NewFloat64Schema()},
				enumParam("type", "Media type", "movie", "tv"),
				flagParam("hideUi", "Hide the player UI"),
			},
			Response: playback.Media{},
		},
		{
			ID: "mediaDetail", Method: "GET", Path: mediaPath, Tag: "Media",
			Summary:  "Media details",
			Params:   []openAPIParam{{Name: "type", In: "path", Description: movieOrTV, Required: true, Schema: enumSchema("movie", "tv")}, numberPath("id")},
			Response: media.Item{},
		},
		{
			ID: "mediaCredits", Method: "GET", Path: mediaPath + "/credits", Tag: "Media",
			Summary:  "Cast and crew",
			Params:   []openAPIParam{{Name: "type", In: "path", Description: movieOrTV, Required: true, Schema: enumSchema("movie", "tv")}, numberPath("id")},
			Response: media.Credits{},
		},
		{
			ID: "mediaRecommendations", Method: "GET", Path: mediaPath + "/recommendations", Tag: "Media",
			Summary:  "Recommendations",
			Params:   []openAPIParam{{Name: "type", In: "path", Description: movieOrTV, Required: true, Schema: enumSchema("movie", "tv")}, numberPath("id"), intParam("page", "Page number"), flagParam("resolve", "Attach availability from the index")},
			Response: media.List{},
		},
		{
			ID: "mediaSimilar", Method: "GET", Path: mediaPath + "/similar", Tag: "Media",
			Summary:  "Similar titles",
			Params:   []openAPIParam{{Name: "type", In: "path", Description: movieOrTV, Required: true, Schema: enumSchema("movie", "tv")}, numberPath("id"), intParam("page", "Page number"), flagParam("resolve", "Attach availability from the index")},
			Response: media.List{},
		},
		{
			ID: "mediaRelatedStudio", Method: "GET", Path: mediaPath + "/related/studio", Tag: "Media",
			Summary:  "Titles from the same studio/company/network",
			Params:   []openAPIParam{{Name: "type", In: "path", Description: movieOrTV, Required: true, Schema: enumSchema("movie", "tv")}, numberPath("id"), intParam("page", "Page number"), flagParam("resolve", "Attach availability from the index")},
			Response: media.List{},
		},
		{
			ID: "mediaRelatedCast", Method: "GET", Path: mediaPath + "/related/cast", Tag: "Media",
			Summary:  "Titles sharing cast and creators",
			Params:   []openAPIParam{{Name: "type", In: "path", Description: movieOrTV, Required: true, Schema: enumSchema("movie", "tv")}, numberPath("id"), intParam("page", "Page number"), flagParam("resolve", "Attach availability from the index")},
			Response: media.List{},
		},
		{
			ID: "mediaSeason", Method: "GET", Path: mediaPath + "/season/{season}", Tag: "Media",
			Summary:  "Season with episodes",
			Params:   []openAPIParam{{Name: "type", In: "path", Description: movieOrTV, Required: true, Schema: enumSchema("movie", "tv")}, numberPath("id"), numberPath("season")},
			Response: media.SeasonInfo{},
		},
		{
			ID: "mediaEpisode", Method: "GET", Path: mediaPath + "/season/{season}/episode/{episode}", Tag: "Media",
			Summary:  "Single episode",
			Params:   []openAPIParam{{Name: "type", In: "path", Description: movieOrTV, Required: true, Schema: enumSchema("movie", "tv")}, numberPath("id"), numberPath("season"), numberPath("episode")},
			Response: media.EpisodeInfo{},
		},
		{
			ID: "person", Method: "GET", Path: "/api/v1/person/{id}", Tag: "People",
			Summary:  "Person details",
			Params:   []openAPIParam{numberPath("id")},
			Response: media.Person{},
		},
		{
			ID: "personCredits", Method: "GET", Path: "/api/v1/person/{id}/credits", Tag: "People",
			Summary:  "Person filmography (movies + TV, sorted by popularity)",
			Params:   []openAPIParam{numberPath("id"), intParam("page", "Page number"), intParam("limit", "Page size (max 50)")},
			Response: media.PersonFilmography{},
		},
		{
			ID: "calendar", Method: "GET", Path: "/api/v1/calendar", Tag: "Calendar",
			Summary:  "Release calendar",
			Params:   []openAPIParam{kindParam("query"), textParam("from", "query", "First date (YYYY-MM-DD)", false), textParam("to", "query", "Last date (YYYY-MM-DD)", false), intParam("page", "Page number"), intParam("limit", "Page size")},
			Response: calendar.Result{},
		},
		{
			ID: "calendarKind", Method: "GET", Path: "/api/v1/calendar/{kind}", Tag: "Calendar",
			Summary:  "Release calendar for one kind",
			Params:   []openAPIParam{kindParam("path"), textParam("from", "query", "First date (YYYY-MM-DD)", false), textParam("to", "query", "Last date (YYYY-MM-DD)", false), intParam("page", "Page number"), intParam("limit", "Page size")},
			Response: calendar.Result{},
		},
		{
			ID: "collections", Method: "GET", Path: "/api/v1/collections", Tag: "Collections",
			Summary: "Editorial collections", Response: []media.Collection{}, ResponseIs: reflect.Slice,
		},
		{
			ID: "collection", Method: "GET", Path: "/api/v1/collections/{slug}", Tag: "Collections",
			Summary:  "Collection items",
			Params:   []openAPIParam{textParam("slug", "path", "Collection slug", true), intParam("page", "Page number"), flagParam("resolve", "Attach availability from the index")},
			Response: media.CollectionPage{},
		},
	}
}

func numberPath(name string) openAPIParam {
	return openAPIParam{Name: name, In: "path", Description: "Numeric id", Required: true, Schema: openapi3.NewFloat64Schema()}
}

func accountOperations() []openAPIOperation {
	return []openAPIOperation{
		{
			ID: "authLogin", Method: "GET", Path: "/api/v1/auth/login", Tag: "Accounts",
			Summary: "Build the Neo ID PKCE login URL",
			Params: []openAPIParam{
				textParam("redirect_uri", "query", "Client redirect URI", false),
				textParam("state", "query", "Opaque state", false),
				textParam("code_challenge", "query", "PKCE code challenge", false),
				textParam("code_challenge_method", "query", "PKCE method", false),
			},
			Response: loginResult{},
		},
		{
			ID: "authCallback", Method: "GET", Path: "/api/v1/auth/callback", Tag: "Accounts",
			Summary: "OAuth callback, sets session cookies and redirects",
			Params: []openAPIParam{
				textParam("code", "query", "Authorization code", true),
				textParam("state", "query", "Opaque state", false),
				textParam("redirect_uri", "query", "Client redirect URI", false),
			},
			Redirect: 302,
		},
		{
			ID: "authMobileCallback", Method: "GET", Path: "/api/v1/auth/mobile-callback", Tag: "Accounts",
			Summary: "Mobile OAuth callback that returns the session",
			Params: []openAPIParam{
				textParam("code", "query", "Authorization code", true),
				textParam("redirect_uri", "query", "Client redirect URI", false),
			},
			Response: account.Session{},
		},
		{
			ID: "authRefresh", Method: "POST", Path: "/api/v1/auth/refresh", Tag: "Accounts",
			Summary: "Rotate the refresh token", Body: refreshBody{}, Response: account.Session{},
		},
		{
			ID: "authLogout", Method: "POST", Path: "/api/v1/auth/logout", Tag: "Accounts",
			Summary: "Revoke one or all sessions", Body: logoutBody{}, Response: loggedOutResult{},
		},
		{
			ID: "authMe", Method: "GET", Path: "/api/v1/auth/me", Tag: "Accounts",
			Summary: "Current user", Secure: true, Response: account.User{},
		},
		{
			ID: "updateProfile", Method: "PATCH", Path: "/api/v1/me", Tag: "Accounts",
			Summary: "Update profile", Secure: true, Body: account.ProfilePatch{}, Response: account.User{},
		},
		{
			ID: "listEntries", Method: "GET", Path: "/api/v1/me/entries", Tag: "Accounts",
			Summary:  "Tracking entries",
			Params:   []openAPIParam{enumParam("status", "Watch status", "current", "planned", "completed", "dropped", "paused", "repeating"), kindParam("query")},
			Secure:   true,
			Response: []account.EntryView{}, ResponseIs: reflect.Slice,
		},
		{
			ID: "upsertEntry", Method: "PUT", Path: "/api/v1/me/entries/{key}", Tag: "Accounts",
			Summary: "Create or update a tracking entry",
			Params:  []openAPIParam{textParam("key", "path", "Catalog key", true)},
			Secure:  true,
			Body:    account.EntryInput{}, Response: account.EntryView{},
		},
		{
			ID: "deleteEntry", Method: "DELETE", Path: "/api/v1/me/entries/{key}", Tag: "Accounts",
			Summary:  "Delete a tracking entry",
			Params:   []openAPIParam{textParam("key", "path", "Catalog key", true)},
			Secure:   true,
			Response: deletedResult{},
		},
		{
			ID: "createPost", Method: "POST", Path: "/api/v1/me/posts", Tag: "Accounts",
			Summary: "Publish a post", Secure: true, Body: postBody{}, Response: account.PostView{},
		},
		{
			ID: "deletePost", Method: "DELETE", Path: "/api/v1/me/posts/{id}", Tag: "Accounts",
			Summary:  "Delete a post",
			Params:   []openAPIParam{textParam("id", "path", "Post id", true)},
			Secure:   true,
			Response: deletedResult{},
		},
		{
			ID: "listMyFavorites", Method: "GET", Path: "/api/v1/me/favorites", Tag: "Accounts",
			Summary:  "My favorites",
			Params:   []openAPIParam{enumParam("type", "Favorite type", "media", "character", "staff")},
			Secure:   true,
			Response: []account.FavoriteView{}, ResponseIs: reflect.Slice,
		},
		{
			ID: "addFavorite", Method: "PUT", Path: "/api/v1/me/favorites/{type}/{id}", Tag: "Accounts",
			Summary: "Add a favorite",
			Params:  []openAPIParam{{Name: "type", In: "path", Description: "Favorite type", Required: true, Schema: enumSchema("media", "character", "staff")}, textParam("id", "path", "Favorite id", true)},
			Secure:  true,
			Body:    favoriteBody{}, Response: account.FavoriteView{},
		},
		{
			ID: "removeFavorite", Method: "DELETE", Path: "/api/v1/me/favorites/{type}/{id}", Tag: "Accounts",
			Summary:  "Remove a favorite",
			Params:   []openAPIParam{{Name: "type", In: "path", Description: "Favorite type", Required: true, Schema: enumSchema("media", "character", "staff")}, textParam("id", "path", "Favorite id", true)},
			Secure:   true,
			Response: removedResult{},
		},
		{
			ID: "avatarUploadURL", Method: "POST", Path: "/api/v1/me/avatar/upload-url", Tag: "Accounts",
			Summary: "Presigned avatar upload", Secure: true, Body: uploadBody{}, Response: uploadResult{},
		},
		{
			ID: "bannerUploadURL", Method: "POST", Path: "/api/v1/me/banner/upload-url", Tag: "Accounts",
			Summary: "Presigned banner upload", Secure: true, Body: uploadBody{}, Response: uploadResult{},
		},
		{
			ID: "userProfile", Method: "GET", Path: "/api/v1/users/{username}", Tag: "Accounts",
			Summary:  "Public profile",
			Params:   []openAPIParam{textParam("username", "path", "Username", true)},
			Response: account.Profile{},
		},
		{
			ID: "userPosts", Method: "GET", Path: "/api/v1/users/{username}/posts", Tag: "Accounts",
			Summary:  "User posts",
			Params:   []openAPIParam{textParam("username", "path", "Username", true), intParam("page", "Page number"), intParam("limit", "Page size")},
			Response: []account.PostView{}, ResponseIs: reflect.Slice,
		},
		{
			ID: "userActivity", Method: "GET", Path: "/api/v1/users/{username}/activity", Tag: "Accounts",
			Summary:  "User activity",
			Params:   []openAPIParam{textParam("username", "path", "Username", true), intParam("page", "Page number"), intParam("limit", "Page size")},
			Response: []account.ActivityItem{}, ResponseIs: reflect.Slice,
		},
		{
			ID: "userFavorites", Method: "GET", Path: "/api/v1/users/{username}/favorites", Tag: "Accounts",
			Summary:  "User favorites",
			Params:   []openAPIParam{textParam("username", "path", "Username", true), enumParam("type", "Favorite type", "media", "character", "staff")},
			Response: []account.FavoriteView{}, ResponseIs: reflect.Slice,
		},
	}
}
