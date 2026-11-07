package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"openruntimes/handler/internal/catalog"
	"openruntimes/handler/internal/platform/jsonx"
	"openruntimes/handler/internal/store"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	usernamePattern = regexp.MustCompile(`^[a-z0-9_]{3,24}$`)
)

var entryStatuses = map[string]bool{
	"watching": true, "completed": true, "planned": true, "paused": true, "dropped": true,
}

var favoriteTypes = map[string]bool{
	"media": true, "character": true, "staff": true,
}

type EntryView struct {
	Key        string   `json:"key"`
	Favorite   bool     `json:"favorite"`
	Kind       string   `json:"kind"`
	Status     string   `json:"status"`
	Score      *float64 `json:"score"`
	Progress   *float64 `json:"progress"`
	Total      *float64 `json:"total"`
	StartDate  string   `json:"startDate"`
	FinishDate string   `json:"finishDate"`
	Rewatches  int      `json:"rewatches"`
	Notes      string   `json:"notes"`
	Private    bool     `json:"private"`
	Title      string   `json:"title"`
	Poster     string   `json:"poster"`
	Genres     []string `json:"genres"`
	UpdatedAt  string   `json:"updatedAt"`
}

type EntryInput struct {
	Kind            *string  `json:"kind"`
	Status          *string  `json:"status"`
	Score           *float64 `json:"score"`
	Progress        *float64 `json:"progress"`
	Total           *float64 `json:"total"`
	StartDate       *string  `json:"startDate"`
	FinishDate      *string  `json:"finishDate"`
	Rewatches       *int     `json:"rewatches"`
	Notes           *string  `json:"notes"`
	Private         *bool    `json:"private"`
	Title           *string  `json:"title"`
	Poster          *string  `json:"poster"`
	Genres          []string `json:"genres"`
	DurationMinutes *float64 `json:"durationMinutes"`
	Favorite        *bool    `json:"favorite"`
}

type Stats struct {
	Anime     int     `json:"anime"`
	TV        int     `json:"tv"`
	Movie     int     `json:"movie"`
	Dorama    int     `json:"dorama"`
	Episodes  float64 `json:"episodes"`
	Days      float64 `json:"days"`
	MeanScore float64 `json:"meanScore"`
}

type GenreCount struct {
	Genre string `json:"genre"`
	Count int    `json:"count"`
}

type FavoriteView struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	Title     string `json:"title"`
	Image     string `json:"image,omitempty"`
	Subtitle  string `json:"subtitle,omitempty"`
	CreatedAt string `json:"createdAt"`
}

type FavoriteCounts struct {
	Media     int `json:"media"`
	Character int `json:"character"`
	Staff     int `json:"staff"`
}

type Profile struct {
	User      User           `json:"user"`
	Stats     Stats          `json:"stats"`
	Genres    []GenreCount   `json:"genres"`
	Entries   []EntryView    `json:"entries"`
	Favorites FavoriteCounts `json:"favorites"`
}

type PostView struct {
	ID        string `json:"id"`
	Body      string `json:"body"`
	ImageURL  string `json:"imageUrl,omitempty"`
	CreatedAt string `json:"createdAt"`
}

type ProfilePatch struct {
	Username    *string `json:"username"`
	DisplayName *string `json:"displayName"`
	Bio         *string `json:"bio"`
	AvatarURL   *string `json:"avatarUrl"`
	BannerURL   *string `json:"bannerUrl"`
}

func (s *Service) UpdateProfile(ctx context.Context, userID string, patch ProfilePatch) (User, error) {
	user, ok, err := s.store.UserByID(ctx, userID)
	if err != nil {
		return User{}, err
	}
	if !ok {
		return User{}, ErrNotFound
	}

	if patch.Username != nil {
		username := strings.ToLower(strings.TrimSpace(*patch.Username))
		if !usernamePattern.MatchString(username) {
			return User{}, errors.New("username must be 3-24 chars: a-z, 0-9, _")
		}
		existing, taken, err := s.store.UserByUsername(ctx, username)
		if err != nil {
			return User{}, err
		}
		if taken && existing.ID != user.ID {
			return User{}, ErrConflict
		}
		user.Username = username
	}
	if patch.DisplayName != nil {
		user.DisplayName = strings.TrimSpace(*patch.DisplayName)
	}
	if patch.Bio != nil {
		user.Bio = strings.TrimSpace(*patch.Bio)
	}
	if patch.AvatarURL != nil {
		if err := validateAssetURL(*patch.AvatarURL); err != nil {
			return User{}, err
		}
		user.AvatarURL = strings.TrimSpace(*patch.AvatarURL)
	}
	if patch.BannerURL != nil {
		if err := validateAssetURL(*patch.BannerURL); err != nil {
			return User{}, err
		}
		user.BannerURL = strings.TrimSpace(*patch.BannerURL)
	}

	user.UpdatedAt = nowISO()
	if err := s.store.UpdateUser(ctx, user); err != nil {
		return User{}, err
	}
	return toUser(user), nil
}

func (s *Service) Profile(ctx context.Context, username, viewerID string) (Profile, error) {
	user, ok, err := s.store.UserByUsername(ctx, strings.ToLower(username))
	if err != nil {
		return Profile{}, err
	}
	if !ok {
		return Profile{}, ErrNotFound
	}

	entries, err := s.store.Entries(ctx, user.ID, "", "")
	if err != nil {
		return Profile{}, err
	}

	own := viewerID != "" && viewerID == user.ID
	favoriteIDs, _ := s.store.FavoriteIDs(ctx, user.ID, "media")
	views := make([]EntryView, 0, len(entries))
	for _, entry := range entries {
		if entry.Private && !own {
			continue
		}
		views = append(views, entryView(entry, favoriteIDs[entry.Key]))
	}

	return Profile{
		User:      toUser(user),
		Stats:     statsOf(entries, own),
		Genres:    genreCounts(entries, own),
		Entries:   views,
		Favorites: s.favoriteCounts(ctx, user.ID),
	}, nil
}

func (s *Service) Entries(ctx context.Context, userID, status, kind string) ([]EntryView, error) {
	entries, err := s.store.Entries(ctx, userID, status, kind)
	if err != nil {
		return nil, err
	}
	favoriteIDs, _ := s.store.FavoriteIDs(ctx, userID, "media")
	views := make([]EntryView, 0, len(entries))
	for _, entry := range entries {
		views = append(views, entryView(entry, favoriteIDs[entry.Key]))
	}
	return views, nil
}

func (s *Service) UpsertEntry(ctx context.Context, userID, key string, input EntryInput) (EntryView, error) {
	if strings.TrimSpace(key) == "" || len(key) > 128 {
		return EntryView{}, errors.New("invalid key")
	}

	existing, ok, err := s.store.EntryByKey(ctx, userID, key)
	if err != nil {
		return EntryView{}, err
	}

	entry := store.Entry{
		UserID:    userID,
		Key:       key,
		Kind:      "movie",
		Status:    "watching",
		CreatedAt: nowISO(),
		Genres:    []string{},
	}
	if ok {
		entry = existing
	}

	if input.Status != nil {
		status := strings.ToLower(strings.TrimSpace(*input.Status))
		if !entryStatuses[status] {
			return EntryView{}, errors.New("unknown status")
		}
		entry.Status = status
	}
	if input.Kind != nil && strings.TrimSpace(*input.Kind) != "" {
		entry.Kind = strings.TrimSpace(*input.Kind)
	}
	if input.Score != nil {
		if *input.Score < 0 || *input.Score > 10 {
			return EntryView{}, errors.New("score must be 0..10")
		}
		entry.Score = nil
		if *input.Score > 0 {
			entry.Score = jsonx.Ptr(*input.Score)
		}
	}
	if input.Progress != nil {
		if *input.Progress < 0 {
			return EntryView{}, errors.New("progress must be positive")
		}
		entry.Progress = jsonx.Ptr(*input.Progress)
	}
	if input.Total != nil {
		entry.Total = jsonx.Ptr(*input.Total)
	}
	if input.StartDate != nil {
		entry.StartDate = strings.TrimSpace(*input.StartDate)
	}
	if input.FinishDate != nil {
		entry.FinishDate = strings.TrimSpace(*input.FinishDate)
	}
	if input.Rewatches != nil && *input.Rewatches >= 0 {
		entry.Rewatches = *input.Rewatches
	}
	if input.Notes != nil {
		entry.Notes = strings.TrimSpace(*input.Notes)
	}
	if input.Private != nil {
		entry.Private = *input.Private
	}
	if input.Title != nil && strings.TrimSpace(*input.Title) != "" {
		entry.Title = strings.TrimSpace(*input.Title)
	}
	if input.Poster != nil {
		entry.Poster = strings.TrimSpace(*input.Poster)
	}
	if len(input.Genres) > 0 {
		entry.Genres = input.Genres
	}
	if input.DurationMinutes != nil && *input.DurationMinutes > 0 {
		entry.DurationMinutes = jsonx.Ptr(*input.DurationMinutes)
	}

	s.enrichEntry(ctx, &entry)
	if entry.Title == "" {
		return EntryView{}, errors.New("title or a known catalog key is required")
	}

	entry.UpdatedAt = nowISO()
	if err := s.store.UpsertEntry(ctx, entry); err != nil {
		return EntryView{}, err
	}

	if input.Favorite != nil {
		if *input.Favorite {
			if err := s.AddFavorite(ctx, userID, FavoriteView{
				Type: "media", ID: key, Title: entry.Title, Image: entry.Poster,
			}); err != nil {
				return EntryView{}, err
			}
		} else if err := s.RemoveFavorite(ctx, userID, "media", key); err != nil {
			return EntryView{}, err
		}
	}

	favorite := false
	if input.Favorite != nil {
		favorite = *input.Favorite
	} else if favoriteIDs, err := s.store.FavoriteIDs(ctx, userID, "media"); err == nil {
		favorite = favoriteIDs[key]
	}
	return entryView(entry, favorite), nil
}

func (s *Service) DeleteEntry(ctx context.Context, userID, key string) error {
	return s.store.DeleteEntry(ctx, userID, key)
}

func (s *Service) CreatePost(ctx context.Context, userID, body, imageURL string) (PostView, error) {
	body = strings.TrimSpace(body)
	imageURL = strings.TrimSpace(imageURL)
	if body == "" && imageURL == "" {
		return PostView{}, errors.New("post must have text or an image")
	}
	if imageURL != "" {
		if err := validateAssetURL(imageURL); err != nil {
			return PostView{}, err
		}
	}

	post := store.Post{
		ID:        randomID(),
		UserID:    userID,
		Body:      body,
		ImageURL:  imageURL,
		CreatedAt: nowISO(),
	}
	if err := s.store.CreatePost(ctx, post); err != nil {
		return PostView{}, err
	}
	return postView(post), nil
}

func (s *Service) Posts(ctx context.Context, username string, page, limit int) ([]PostView, error) {
	user, ok, err := s.store.UserByUsername(ctx, strings.ToLower(username))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}

	posts, err := s.store.PostsByUser(ctx, user.ID, pageSize(limit), (page-1)*pageSize(limit))
	if err != nil {
		return nil, err
	}
	views := make([]PostView, 0, len(posts))
	for _, post := range posts {
		views = append(views, postView(post))
	}
	return views, nil
}

func (s *Service) DeletePost(ctx context.Context, userID, id string) (bool, error) {
	return s.store.DeletePost(ctx, userID, id)
}

func (s *Service) enrichEntry(ctx context.Context, entry *store.Entry) {
	if entry.Title != "" && len(entry.Genres) > 0 {
		return
	}

	hits, err := s.catalog.AvailabilityByKeys(ctx, []string{entry.Key})
	if err != nil {
		return
	}
	hit, ok := hits[entry.Key]
	if !ok {
		return
	}

	var card catalog.Card
	if err := json.Unmarshal(hit.Payload, &card); err != nil {
		return
	}
	if entry.Title == "" {
		entry.Title = card.Title
	}
	if entry.Poster == "" && card.Poster != nil {
		entry.Poster = *card.Poster
	}
	if len(entry.Genres) == 0 {
		entry.Genres = card.Genres
	}
	if card.Kind != "" {
		entry.Kind = string(card.Kind)
	}
}

func statsOf(entries []store.Entry, includePrivate bool) Stats {
	stats := Stats{}
	var scoreSum float64
	var scoreCount float64
	var minutes float64

	for _, entry := range entries {
		if entry.Private && !includePrivate {
			continue
		}
		switch entry.Kind {
		case "anime":
			stats.Anime++
		case "tv":
			stats.TV++
		case "dorama":
			stats.Dorama++
		default:
			stats.Movie++
		}
		if entry.Progress != nil {
			stats.Episodes += *entry.Progress
			if entry.DurationMinutes != nil {
				minutes += *entry.Progress * *entry.DurationMinutes
			}
		}
		if entry.Score != nil {
			scoreSum += *entry.Score
			scoreCount++
		}
	}

	stats.Days = minutes / 1440
	if scoreCount > 0 {
		stats.MeanScore = scoreSum / scoreCount
	}
	return stats
}

func genreCounts(entries []store.Entry, includePrivate bool) []GenreCount {
	counts := map[string]int{}
	for _, entry := range entries {
		if entry.Private && !includePrivate {
			continue
		}
		for _, genre := range entry.Genres {
			counts[genre]++
		}
	}

	list := make([]GenreCount, 0, len(counts))
	for genre, count := range counts {
		list = append(list, GenreCount{Genre: genre, Count: count})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Count != list[j].Count {
			return list[i].Count > list[j].Count
		}
		return list[i].Genre < list[j].Genre
	})
	return list
}

func entryView(entry store.Entry, favorite bool) EntryView {
	return EntryView{
		Key:        entry.Key,
		Favorite:   favorite,
		Kind:       entry.Kind,
		Status:     entry.Status,
		Score:      entry.Score,
		Progress:   entry.Progress,
		Total:      entry.Total,
		StartDate:  entry.StartDate,
		FinishDate: entry.FinishDate,
		Rewatches:  entry.Rewatches,
		Notes:      entry.Notes,
		Private:    entry.Private,
		Title:      entry.Title,
		Poster:     entry.Poster,
		Genres:     entry.Genres,
		UpdatedAt:  entry.UpdatedAt,
	}
}

func postView(post store.Post) PostView {
	return PostView{ID: post.ID, Body: post.Body, ImageURL: post.ImageURL, CreatedAt: post.CreatedAt}
}

func validateAssetURL(value string) error {
	if value == "" {
		return nil
	}
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return errors.New("url must be http(s)")
	}
	return nil
}

func pageSize(limit int) int {
	if limit <= 0 {
		return 20
	}
	return min(limit, 100)
}

type ActivityItem struct {
	Type  string     `json:"type"`
	At    string     `json:"at"`
	Post  *PostView  `json:"post,omitempty"`
	Entry *EntryView `json:"entry,omitempty"`
}

func (s *Service) Activity(ctx context.Context, username, viewerID string, page, limit int) ([]ActivityItem, error) {
	user, ok, err := s.store.UserByUsername(ctx, strings.ToLower(username))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}

	own := viewerID != "" && viewerID == user.ID
	entries, err := s.store.Entries(ctx, user.ID, "", "")
	if err != nil {
		return nil, err
	}
	posts, err := s.store.PostsByUser(ctx, user.ID, 100, 0)
	if err != nil {
		return nil, err
	}

	items := []ActivityItem{}
	for _, post := range posts {
		view := postView(post)
		items = append(items, ActivityItem{Type: "post", At: post.CreatedAt, Post: &view})
	}
	for _, entry := range entries {
		if entry.Private && !own {
			continue
		}
		view := entryView(entry, false)
		items = append(items, ActivityItem{Type: "entry", At: entry.UpdatedAt, Entry: &view})
	}

	sort.SliceStable(items, func(i, j int) bool { return items[i].At > items[j].At })

	size := pageSize(limit)
	start := max(0, (page-1)*size)
	if start > len(items) {
		start = len(items)
	}
	end := min(start+size, len(items))
	return items[start:end], nil
}

func (s *Service) AddFavorite(ctx context.Context, userID string, favorite FavoriteView) error {
	favorite.Type = strings.ToLower(strings.TrimSpace(favorite.Type))
	favorite.ID = strings.TrimSpace(favorite.ID)
	favorite.Title = strings.TrimSpace(favorite.Title)

	if !favoriteTypes[favorite.Type] {
		return errors.New("type must be media, character or staff")
	}
	if favorite.ID == "" || len(favorite.ID) > 128 {
		return errors.New("invalid favorite id")
	}
	if favorite.Title == "" {
		return errors.New("favorite title is required")
	}
	if err := validateAssetURL(favorite.Image); err != nil {
		return err
	}

	return s.store.AddFavorite(ctx, store.Favorite{
		UserID:    userID,
		Type:      favorite.Type,
		ID:        favorite.ID,
		Title:     favorite.Title,
		Image:     strings.TrimSpace(favorite.Image),
		Subtitle:  strings.TrimSpace(favorite.Subtitle),
		CreatedAt: nowISO(),
	})
}

func (s *Service) RemoveFavorite(ctx context.Context, userID, favoriteType, id string) error {
	favoriteType = strings.ToLower(strings.TrimSpace(favoriteType))
	if !favoriteTypes[favoriteType] {
		return errors.New("type must be media, character or staff")
	}
	return s.store.RemoveFavorite(ctx, userID, favoriteType, strings.TrimSpace(id))
}

func (s *Service) Favorites(ctx context.Context, username, favoriteType, viewerID string) ([]FavoriteView, error) {
	user, ok, err := s.store.UserByUsername(ctx, strings.ToLower(username))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}

	favoriteType = strings.ToLower(strings.TrimSpace(favoriteType))
	if favoriteType != "" && !favoriteTypes[favoriteType] {
		return nil, errors.New("type must be media, character or staff")
	}

	return s.FavoritesByID(ctx, user.ID, favoriteType)
}

func (s *Service) FavoritesByID(ctx context.Context, userID, favoriteType string) ([]FavoriteView, error) {
	favoriteType = strings.ToLower(strings.TrimSpace(favoriteType))
	if favoriteType != "" && !favoriteTypes[favoriteType] {
		return nil, errors.New("type must be media, character or staff")
	}

	favorites, err := s.store.Favorites(ctx, userID, favoriteType)
	if err != nil {
		return nil, err
	}

	views := make([]FavoriteView, 0, len(favorites))
	for _, favorite := range favorites {
		views = append(views, FavoriteView{
			Type:      favorite.Type,
			ID:        favorite.ID,
			Title:     favorite.Title,
			Image:     favorite.Image,
			Subtitle:  favorite.Subtitle,
			CreatedAt: favorite.CreatedAt,
		})
	}
	return views, nil
}

func (s *Service) favoriteCounts(ctx context.Context, userID string) FavoriteCounts {
	counts := FavoriteCounts{}
	favorites, err := s.store.Favorites(ctx, userID, "")
	if err != nil {
		return counts
	}
	for _, favorite := range favorites {
		switch favorite.Type {
		case "media":
			counts.Media++
		case "character":
			counts.Character++
		case "staff":
			counts.Staff++
		}
	}
	return counts
}
