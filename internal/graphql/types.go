package graphql

type card struct {
	Key           string   `graphql:"key"`
	Kind          string   `graphql:"kind"`
	TMDBID        *float64 `graphql:"tmdbId"`
	KPID          *float64 `graphql:"kpId"`
	IMDBID        *string  `graphql:"imdbId"`
	ShikimoriID   *float64 `graphql:"shikimoriId"`
	AniListID     *float64 `graphql:"anilistId"`
	MALID         *float64 `graphql:"malId"`
	AniListRating *float64 `graphql:"anilistRating"`
	AniListVotes  *float64 `graphql:"anilistVotes"`
	Title         string   `graphql:"title"`
	TitleOriginal *string  `graphql:"titleOriginal"`
	Year          *int32   `graphql:"year"`
	ReleaseDate   *string  `graphql:"releaseDate"`
	Poster        *string  `graphql:"poster"`
	Description   *string  `graphql:"description"`
	Rating        *float64 `graphql:"rating"`
	Votes         *float64 `graphql:"votes"`
	Genres        []string `graphql:"genres"`
	GenresRu      []string `graphql:"genresRu"`
	Tags          []string `graphql:"tags"`
	TagsRu        []string `graphql:"tagsRu"`
	Countries     []string `graphql:"countries"`
	Studios       []string `graphql:"studios"`
	Status        *string  `graphql:"status"`
	Seasons       *float64 `graphql:"seasons"`
	Episodes      *float64 `graphql:"episodes"`
	LastSeason    *float64 `graphql:"lastSeason"`
	LastEpisode   *float64 `graphql:"lastEpisode"`
	AgeRating     *string  `graphql:"ageRating"`
	Available     bool     `graphql:"available"`
}

type searchResult struct {
	Items        []*card `graphql:"items"`
	Page         int32   `graphql:"page"`
	TotalPages   int32   `graphql:"totalPages"`
	TotalResults int32   `graphql:"totalResults"`
}

type cardPage struct {
	Kind         string  `graphql:"kind"`
	List         string  `graphql:"list"`
	Page         int32   `graphql:"page"`
	TotalPages   int32   `graphql:"totalPages"`
	TotalResults int32   `graphql:"totalResults"`
	GeneratedAt  *string `graphql:"generatedAt"`
	Items        []*card `graphql:"items"`
}

type genre struct {
	ID   float64 `graphql:"id"`
	Name string  `graphql:"name"`
}

type mediaSeason struct {
	SeasonNumber float64 `graphql:"seasonNumber"`
	EpisodeCount float64 `graphql:"episodeCount"`
	Name         string  `graphql:"name"`
	AirDate      *string `graphql:"airDate"`
	Poster       *string `graphql:"poster"`
}

type mediaItem struct {
	MediaType        string        `graphql:"mediaType"`
	TMDBID           float64       `graphql:"tmdbId"`
	Title            string        `graphql:"title"`
	OriginalTitle    *string       `graphql:"originalTitle"`
	Overview         *string       `graphql:"overview"`
	Poster           *string       `graphql:"poster"`
	Backdrop         *string       `graphql:"backdrop"`
	ReleaseDate      *string       `graphql:"releaseDate"`
	Genres           []genre       `graphql:"genres"`
	VoteAverage      float64       `graphql:"voteAverage"`
	VoteCount        float64       `graphql:"voteCount"`
	Popularity       float64       `graphql:"popularity"`
	Runtime          *float64      `graphql:"runtime"`
	NumberOfSeasons  *float64      `graphql:"numberOfSeasons"`
	NumberOfEpisodes *float64      `graphql:"numberOfEpisodes"`
	Status           *string       `graphql:"status"`
	Tagline          *string       `graphql:"tagline"`
	Seasons          []mediaSeason `graphql:"seasons"`
	IMDBID           *string       `graphql:"imdbId"`
	KPID             *float64      `graphql:"kpId"`
	ShikimoriID      *float64      `graphql:"shikimoriId"`
	Available        bool          `graphql:"available"`
	Providers        []string      `graphql:"providers"`
	CatalogKey       *string       `graphql:"catalogKey"`
	AgeRating        *string       `graphql:"ageRating"`
	Logo             *string       `graphql:"logo"`
	Logos            []string      `graphql:"logos"`
	ProviderRating   *float64      `graphql:"providerRating"`
	ProviderVotes    *float64      `graphql:"providerVotes"`
}

type mediaCharacter struct {
	ID          float64  `graphql:"id"`
	Name        string   `graphql:"name"`
	NameRussian *string  `graphql:"nameRussian"`
	Image       *string  `graphql:"image"`
	Role        string   `graphql:"role"`
	Seiyuu      []string `graphql:"seiyuu"`
}

type playbackIDs struct {
	KPID        *float64 `graphql:"kpId"`
	IMDBID      *string  `graphql:"imdbId"`
	TMDBID      *float64 `graphql:"tmdbId"`
	ShikimoriID *float64 `graphql:"shikimoriId"`
}

type playbackProvider struct {
	Provider string  `graphql:"provider"`
	Quality  *string `graphql:"quality"`
	URL      string  `graphql:"url"`
	Type     string  `graphql:"type"`
}

type playbackQuality struct {
	Quality   *string            `graphql:"quality"`
	Providers []playbackProvider `graphql:"providers"`
}

type playbackTranslation struct {
	Name      *string           `graphql:"name"`
	Type      *string           `graphql:"type"`
	Qualities []playbackQuality `graphql:"qualities"`
}

type playbackEpisode struct {
	Episode      *int32                `graphql:"episode"`
	Translations []playbackTranslation `graphql:"translations"`
}

type playbackSeason struct {
	Season   *int32            `graphql:"season"`
	Episodes []playbackEpisode `graphql:"episodes"`
}

type playbackMedia struct {
	Kind    *string          `graphql:"kind"`
	IDs     playbackIDs      `graphql:"ids"`
	Seasons []playbackSeason `graphql:"seasons"`
}

type calendarItem struct {
	Provider        string   `graphql:"provider"`
	Kind            string   `graphql:"kind"`
	Event           string   `graphql:"event"`
	ID              string   `graphql:"id"`
	TMDBID          *float64 `graphql:"tmdbId"`
	Title           string   `graphql:"title"`
	TitleOriginal   *string  `graphql:"titleOriginal"`
	Poster          *string  `graphql:"poster"`
	Season          *float64 `graphql:"season"`
	Episode         *float64 `graphql:"episode"`
	AirsAt          string   `graphql:"airsAt"`
	DurationMinutes *float64 `graphql:"durationMinutes"`
	Status          *string  `graphql:"status"`
	EpisodesTotal   *float64 `graphql:"episodesTotal"`
	EpisodesAired   *float64 `graphql:"episodesAired"`
	Country         *string  `graphql:"country"`
	CatalogKey      *string  `graphql:"catalogKey"`
	Available       bool     `graphql:"available"`
}

type calendarResult struct {
	Source       string         `graphql:"source"`
	GeneratedAt  string         `graphql:"generatedAt"`
	Items        []calendarItem `graphql:"items"`
	Page         int32          `graphql:"page"`
	TotalPages   int32          `graphql:"totalPages"`
	TotalResults int32          `graphql:"totalResults"`
}

type collection struct {
	Slug        string   `graphql:"slug"`
	Title       string   `graphql:"title"`
	Description string   `graphql:"description"`
	Kind        string   `graphql:"kind"`
	Covers      []string `graphql:"covers"`
	Total       int32    `graphql:"total"`
}

type collectionItem struct {
	Key           string   `graphql:"key"`
	Kind          string   `graphql:"kind"`
	KPID          float64  `graphql:"kpId"`
	IMDBID        *string  `graphql:"imdbId"`
	Title         string   `graphql:"title"`
	TitleOriginal *string  `graphql:"titleOriginal"`
	Year          *float64 `graphql:"year"`
	Poster        *string  `graphql:"poster"`
	Rating        *float64 `graphql:"rating"`
	Genres        []string `graphql:"genres"`
	Available     *bool    `graphql:"available"`
	CatalogKey    *string  `graphql:"catalogKey"`
}

type collectionPage struct {
	Collection   collection       `graphql:"collection"`
	Items        []collectionItem `graphql:"items"`
	Page         int32            `graphql:"page"`
	TotalPages   int32            `graphql:"totalPages"`
	TotalResults int32            `graphql:"totalResults"`
}

type castMember struct {
	ID        float64 `graphql:"id"`
	Name      string  `graphql:"name"`
	Character string  `graphql:"character"`
	Profile   *string `graphql:"profile"`
	Order     float64 `graphql:"order"`
}

type crewMember struct {
	ID         float64 `graphql:"id"`
	Name       string  `graphql:"name"`
	Job        string  `graphql:"job"`
	Department string  `graphql:"department"`
	Profile    *string `graphql:"profile"`
}

type credits struct {
	Cast []castMember `graphql:"cast"`
	Crew []crewMember `graphql:"crew"`
}

type person struct {
	TMDBID     float64  `graphql:"tmdbId"`
	Name       string   `graphql:"name"`
	Profile    *string  `graphql:"profile"`
	Profiles   []string `graphql:"profiles"`
	Department string   `graphql:"department"`
}

type personCredit struct {
	TMDBID        float64 `graphql:"tmdbId"`
	MediaType     string  `graphql:"mediaType"`
	Title         string  `graphql:"title"`
	OriginalTitle *string `graphql:"originalTitle"`
	Overview      *string `graphql:"overview"`
	Poster        *string `graphql:"poster"`
	ReleaseDate   *string `graphql:"releaseDate"`
	VoteAverage   float64 `graphql:"voteAverage"`
	VoteCount     float64 `graphql:"voteCount"`
	Popularity    float64 `graphql:"popularity"`
	Role          *string `graphql:"role"`
	CreditType    string  `graphql:"creditType"`
}

type personFilmography struct {
	Items        []personCredit `graphql:"items"`
	Page         int32          `graphql:"page"`
	TotalPages   int32          `graphql:"totalPages"`
	TotalResults int32          `graphql:"totalResults"`
}

type mediaListItem struct {
	MediaType     string  `graphql:"mediaType"`
	TMDBID        float64 `graphql:"tmdbId"`
	Title         string  `graphql:"title"`
	OriginalTitle *string `graphql:"originalTitle"`
	Overview      *string `graphql:"overview"`
	Poster        *string `graphql:"poster"`
	Backdrop      *string `graphql:"backdrop"`
	ReleaseDate   *string `graphql:"releaseDate"`
	VoteAverage   float64 `graphql:"voteAverage"`
	VoteCount     float64 `graphql:"voteCount"`
	Popularity    float64 `graphql:"popularity"`
	Available     *bool   `graphql:"available"`
	CatalogKey    *string `graphql:"catalogKey"`
}

type mediaList struct {
	Items        []mediaListItem `graphql:"items"`
	Page         int32           `graphql:"page"`
	TotalPages   int32           `graphql:"totalPages"`
	TotalResults int32           `graphql:"totalResults"`
	Label        *string         `graphql:"label"`
}

type episodeItem struct {
	EpisodeNumber int32    `graphql:"episodeNumber"`
	Name          string   `graphql:"name"`
	Overview      *string  `graphql:"overview"`
	AirDate       *string  `graphql:"airDate"`
	Still         *string  `graphql:"still"`
	VoteAverage   float64  `graphql:"voteAverage"`
	VoteCount     float64  `graphql:"voteCount"`
	Runtime       *float64 `graphql:"runtime"`
}

type seasonDetails struct {
	SeasonNumber int32         `graphql:"seasonNumber"`
	Name         string        `graphql:"name"`
	Overview     *string       `graphql:"overview"`
	AirDate      *string       `graphql:"airDate"`
	Poster       *string       `graphql:"poster"`
	Episodes     []episodeItem `graphql:"episodes"`
}
