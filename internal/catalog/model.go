package catalog

type Kind string

const (
	KindMovie  Kind = "movie"
	KindTV     Kind = "tv"
	KindAnime  Kind = "anime"
	KindDorama Kind = "dorama"
)

type Status string

const (
	StatusOngoing  Status = "ongoing"
	StatusReleased Status = "released"
	StatusAnons    Status = "anons"
)

type Metrics struct {
	KP          *float64 `json:"kp"`
	IMDB        *float64 `json:"imdb"`
	Shikimori   *float64 `json:"shikimori,omitempty"`
	MyDramaList *float64 `json:"mydramalist,omitempty"`
	AniList     *float64 `json:"anilist,omitempty"`
}

type AllohaSnapshot struct {
	TokenMovie   *string  `json:"tokenMovie"`
	Name         string   `json:"name"`
	OriginalName *string  `json:"originalName"`
	Year         *int     `json:"year"`
	CategoryID   *float64 `json:"categoryId"`
	Genres       []string `json:"genres"`
	Countries    []string `json:"countries"`
	Poster       *string  `json:"poster"`
	Quality      *string  `json:"quality"`
	Translation  *string  `json:"translation"`
	Description  *string  `json:"description"`
	Ratings      Metrics  `json:"ratings"`
	LastSeason   *float64 `json:"lastSeason"`
	LastEpisode  *float64 `json:"lastEpisode"`
	KPID         *float64 `json:"kpId"`
	IMDBID       *string  `json:"imdbId"`
	TMDBID       *float64 `json:"tmdbId"`
	Date         *string  `json:"date"`
}

type KodikTranslationSnapshot struct {
	ID            *float64 `json:"id"`
	Title         *string  `json:"title"`
	Type          *string  `json:"type"`
	Quality       *string  `json:"quality"`
	EpisodesCount *float64 `json:"episodesCount"`
	LastSeason    *float64 `json:"lastSeason"`
	LastEpisode   *float64 `json:"lastEpisode"`
	UpdatedAt     *string  `json:"updatedAt"`
}

type KodikSnapshot struct {
	ID            string                     `json:"id"`
	Title         string                     `json:"title"`
	TitleOriginal *string                    `json:"titleOriginal"`
	Year          *int                       `json:"year"`
	Type          string                     `json:"type"`
	Poster        *string                    `json:"poster"`
	Description   *string                    `json:"description"`
	Genres        []string                   `json:"genres"`
	Tags          []string                   `json:"tags"`
	Countries     []string                   `json:"countries"`
	Studios       []string                   `json:"studios"`
	AgeRating     *string                    `json:"ageRating,omitempty"`
	Status        *Status                    `json:"status"`
	Ratings       Metrics                    `json:"ratings"`
	Votes         Metrics                    `json:"votes"`
	KPID          *float64                   `json:"kpId"`
	IMDBID        *string                    `json:"imdbId"`
	ShikimoriID   *float64                   `json:"shikimoriId,omitempty"`
	LastSeason    *float64                   `json:"lastSeason"`
	LastEpisode   *float64                   `json:"lastEpisode"`
	EpisodesTotal *float64                   `json:"episodesTotal"`
	CreatedAt     *string                    `json:"createdAt"`
	UpdatedAt     *string                    `json:"updatedAt"`
	Playable      bool                       `json:"playable"`
	Translations  []KodikTranslationSnapshot `json:"translations"`
}

type Record struct {
	Version       int             `json:"version"`
	Key           string          `json:"key"`
	Kind          Kind            `json:"kind"`
	TMDBID        *float64        `json:"tmdbId"`
	KPID          *float64        `json:"kpId"`
	IMDBID        *string         `json:"imdbId"`
	ShikimoriID   *float64        `json:"shikimoriId,omitempty"`
	Title         string          `json:"title"`
	TitleOriginal *string         `json:"titleOriginal"`
	Year          *int            `json:"year"`
	Poster        *string         `json:"poster"`
	Description   *string         `json:"description"`
	Genres        []string        `json:"genres"`
	Tags          []string        `json:"tags"`
	Countries     []string        `json:"countries"`
	Studios       []string        `json:"studios"`
	AgeRating     *string         `json:"ageRating,omitempty"`
	Status        *Status         `json:"status"`
	Rating        Metrics         `json:"rating"`
	Votes         Metrics         `json:"votes"`
	Translations  []string        `json:"translations"`
	Quality       []string        `json:"quality"`
	Seasons       *float64        `json:"seasons"`
	Episodes      *float64        `json:"episodes"`
	LastSeason    *float64        `json:"lastSeason"`
	LastEpisode   *float64        `json:"lastEpisode"`
	CreatedAt     *string         `json:"createdAt"`
	UpdatedAt     string          `json:"updatedAt"`
	Alloha        *AllohaSnapshot `json:"alloha,omitempty"`
	Kodik         *KodikSnapshot  `json:"kodik,omitempty"`
}

type Card struct {
	Key           string   `json:"key"`
	Kind          Kind     `json:"kind"`
	TMDBID        *float64 `json:"tmdbId,omitempty"`
	KPID          *float64 `json:"kpId,omitempty"`
	IMDBID        *string  `json:"imdbId,omitempty"`
	ShikimoriID   *float64 `json:"shikimoriId,omitempty"`
	AniListID     *float64 `json:"anilistId,omitempty"`
	MALID         *float64 `json:"malId,omitempty"`
	AniListRating *float64 `json:"anilistRating,omitempty"`
	AniListVotes  *float64 `json:"anilistVotes,omitempty"`
	Title         string   `json:"title"`
	TitleOriginal *string  `json:"titleOriginal,omitempty"`
	Year          *int     `json:"year,omitempty"`
	ReleaseDate   *string  `json:"releaseDate,omitempty"`
	Poster        *string  `json:"poster,omitempty"`
	Description   *string  `json:"description,omitempty"`
	Rating        *float64 `json:"rating,omitempty"`
	Votes         *float64 `json:"votes,omitempty"`
	Genres        []string `json:"genres,omitempty"`
	GenresRu      []string `json:"genresRu,omitempty"`
	Tags          []string `json:"tags,omitempty"`
	TagsRu        []string `json:"tagsRu,omitempty"`
	Countries     []string `json:"countries,omitempty"`
	Studios       []string `json:"studios,omitempty"`
	AgeRating     *string  `json:"ageRating,omitempty"`
	Status        *Status  `json:"status,omitempty"`
	Seasons       *float64 `json:"seasons,omitempty"`
	Episodes      *float64 `json:"episodes,omitempty"`
	LastSeason    *float64 `json:"lastSeason,omitempty"`
	LastEpisode   *float64 `json:"lastEpisode,omitempty"`
	UpdatedAt     string   `json:"updatedAt"`
	Available     bool     `json:"available"`
	Aliases       []string `json:"-"`
}

type Payload struct {
	Provider string
	Key      string
	Kind     Kind
	Alloha   *AllohaSnapshot
	Kodik    *KodikSnapshot
}

func (p *Payload) IDs() (kp, tmdb, shikimori *float64, imdb *string) {
	if p.Alloha != nil {
		return p.Alloha.KPID, p.Alloha.TMDBID, nil, p.Alloha.IMDBID
	}
	if p.Kodik != nil {
		return p.Kodik.KPID, nil, p.Kodik.ShikimoriID, p.Kodik.IMDBID
	}
	return nil, nil, nil, nil
}
