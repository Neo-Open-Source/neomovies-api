package catalog

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"openruntimes/handler/internal/platform/jsonx"
	"openruntimes/handler/internal/provider/alloha"
	"openruntimes/handler/internal/provider/kodik"
)

const isoLayout = "2006-01-02T15:04:05.000Z07:00"

var genreAliases = map[string]string{
	"аниме":              "",
	"anime":              "",
	"боевик":             "action",
	"экшен":              "action",
	"action":             "action",
	"приключения":        "adventure",
	"adventure":          "adventure",
	"комедия":            "comedy",
	"comedy":             "comedy",
	"драма":              "drama",
	"drama":              "drama",
	"фэнтези":            "fantasy",
	"fantasy":            "fantasy",
	"фантастика":         "sci-fi",
	"научная фантастика": "sci-fi",
	"sci-fi":             "sci-fi",
	"science fiction":    "sci-fi",
	"ужасы":              "horror",
	"horror":             "horror",
	"триллер":            "thriller",
	"thriller":           "thriller",
	"детектив":           "mystery",
	"mystery":            "mystery",
	"романтика":          "romance",
	"romance":            "romance",
	"мелодрама":          "romance",
	"музыка":             "music",
	"music":              "music",
	"военный":            "military",
	"military":           "military",
	"история":            "history",
	"history":            "history",
	"семейный":           "family",
	"family":             "family",
	"документальный":     "documentary",
	"documentary":        "documentary",
	"короткометражка":    "short",
	"short":              "short",
	"вестерн":            "western",
	"western":            "western",
	"нуар":               "noir",
	"noir":               "noir",
	"киберпанк":          "cyberpunk",
	"cyberpunk":          "cyberpunk",
	"постапокалипсис":    "post-apocalyptic",
	"post-apocalyptic":   "post-apocalyptic",
	"супергерои":         "superhero",
	"superhero":          "superhero",
	"юри":                "yuri",
	"yuri":               "yuri",
	"яой":                "yaoi",
	"yaoi":               "yaoi",
	"сверхъестественное": "supernatural",
	"исторический":       "history",
	"взрослые персонажи": "adult-characters",
	"удостоено наград":   "award-winning",
	"мифология":          "mythology",
	"тайна":              "mystery",
	"политика":           "politics",
	"медицина":           "medicine",
	"музыкальный":        "music",
	"военное":            "military",
	"самураи":            "samurai",
	"ниндзя":             "ninja",
	"космос":             "space",
	"роботы":             "robots",
	"вампиры":            "vampires",
	"демоны":             "demons",
	"магия":              "magic",
	"жестокость":         "violence",
	"выживание":          "survival",
	"путешествие во времени": "time-travel",
	"школа-интернат":         "boarding-school",
	"любовный треугольник":   "love-triangle",
	"взросление":             "coming-of-age",
	"антиутопия":             "dystopia",
	"дзёсэй":                 "josei",
	"пародия":                "parody",
	"parody":                 "parody",
	"спорт":                  "sport",
	"sport":                  "sport",
	"сенэн":                  "shounen",
	"shounen":                "shounen",
	"сэйнен":                 "seinen",
	"seinen":                 "seinen",
	"седзё":                  "shoujo",
	"shoujo":                 "shoujo",
	"дзосэй":                 "josei",
	"josei":                  "josei",
	"меха":                   "mecha",
	"mecha":                  "mecha",
	"исэкай":                 "isekai",
	"isekai":                 "isekai",
	"повседневность":         "slice-of-life",
	"slice of life":          "slice-of-life",
	"гарем":                  "harem",
	"harem":                  "harem",
	"этти":                   "ecchi",
	"ecchi":                  "ecchi",
	"махо-седзё":             "mahou-shoujo",
	"mahou shoujo":           "mahou-shoujo",
	"кодомо":                 "kodomo",
	"kodomo":                 "kodomo",
	"школа":                  "school",
	"school":                 "school",
	"боевые искусства":       "martial-arts",
	"martial arts":           "martial-arts",
	"super power":            "super-power",
	"supernatural":           "supernatural",
	"мистика":                "mystery",
	"гэг-юмор":               "gag-humor",
	"gag humor":              "gag-humor",
	"сенен":                  "seinen",
	"сенэн-ай":               "shounen-ai",
	"shounen ai":             "shounen-ai",
	"седзё-ай":               "shoujo-ai",
	"shoujo ai":              "shoujo-ai",
	"психологическое":        "psychological",
	"psychological":          "psychological",
	"криминал":               "crime",
	"crime":                  "crime",
	"биография":              "biography",
	"biography":              "biography",
	"мультфильм":             "animation",
	"мультсериал":            "animation",
	"animation":              "animation",
	"ток-шоу":                "talk-show",
	"talk show":              "talk-show",
	"реальное тв":            "reality",
	"reality":                "reality",
	"церемония":              "ceremony",
	"новости":                "news",
	"news":                   "news",
	"концерт":                "concert",
	"concert":                "concert",
	"стендап":                "stand-up",
	"stand-up":               "stand-up",
	"для взрослых":           "adult",
	"adult":                  "adult",
	"хентай":                 "hentai",
	"hentai":                 "hentai",
}

var countryAliases = map[string]string{
	"япония":                   "JP",
	"japan":                    "JP",
	"сша":                      "US",
	"usa":                      "US",
	"united states":            "US",
	"united states of america": "US",
	"великобритания":           "GB",
	"united kingdom":           "GB",
	"uk":                       "GB",
	"корея южная":              "KR",
	"южная корея":              "KR",
	"south korea":              "KR",
	"korea":                    "KR",
	"китай":                    "CN",
	"china":                    "CN",
	"канада":                   "CA",
	"canada":                   "CA",
	"франция":                  "FR",
	"france":                   "FR",
	"германия":                 "DE",
	"germany":                  "DE",
	"италия":                   "IT",
	"italy":                    "IT",
	"испания":                  "ES",
	"spain":                    "ES",
	"австралия":                "AU",
	"australia":                "AU",
	"индия":                    "IN",
	"india":                    "IN",
	"турция":                   "TR",
	"turkey":                   "TR",
	"таиланд":                  "TH",
	"thailand":                 "TH",
	"тайвань":                  "TW",
	"taiwan":                   "TW",
	"польша":                   "PL",
	"poland":                   "PL",
	"бразилия":                 "BR",
	"brazil":                   "BR",
	"мексика":                  "MX",
	"mexico":                   "MX",
	"россия":                   "RU",
	"russia":                   "RU",
	"украина":                  "UA",
	"ukraine":                  "UA",
	"швеция":                   "SE",
	"sweden":                   "SE",
	"дания":                    "DK",
	"denmark":                  "DK",
	"норвегия":                 "NO",
	"norway":                   "NO",
	"финляндия":                "FI",
	"finland":                  "FI",
	"нидерланды":               "NL",
	"netherlands":              "NL",
	"бельгия":                  "BE",
	"belgium":                  "BE",
	"швейцария":                "CH",
	"ссср":                     "SU",
	"soviet union":             "SU",
	"ussr":                     "SU",
	"чехословакия":             "CS",
	"czechoslovakia":           "CS",
	"югославия":                "YU",
	"yugoslavia":               "YU",
	"гдр":                      "DD",
	"east germany":             "DD",
	"фрг":                      "DE",
	"west germany":             "DE",
	"северная корея":           "KP",
	"north korea":              "KP",
	"гонконг":                  "HK",
	"hong kong":                "HK",
	"новая зеландия":           "NZ",
	"new zealand":              "NZ",
	"ирландия":                 "IE",
	"ireland":                  "IE",
	"португалия":               "PT",
	"portugal":                 "PT",
	"греция":                   "GR",
	"greece":                   "GR",
	"израиль":                  "IL",
	"israel":                   "IL",
	"египет":                   "EG",
	"egypt":                    "EG",
	"аргентина":                "AR",
	"argentina":                "AR",
	"чехия":                    "CZ",
	"czech republic":           "CZ",
	"czechia":                  "CZ",
	"венгрия":                  "HU",
	"hungary":                  "HU",
	"румыния":                  "RO",
	"romania":                  "RO",
	"болгария":                 "BG",
	"bulgaria":                 "BG",
	"сербия":                   "RS",
	"serbia":                   "RS",
	"хорватия":                 "HR",
	"croatia":                  "HR",
	"словения":                 "SI",
	"slovenia":                 "SI",
	"словакия":                 "SK",
	"slovakia":                 "SK",
	"исландия":                 "IS",
	"iceland":                  "IS",
	"эстония":                  "EE",
	"estonia":                  "EE",
	"латвия":                   "LV",
	"latvia":                   "LV",
	"литва":                    "LT",
	"lithuania":                "LT",
	"беларусь":                 "BY",
	"belarus":                  "BY",
	"казахстан":                "KZ",
	"kazakhstan":               "KZ",
	"грузия":                   "GE",
	"georgia":                  "GE",
	"армения":                  "AM",
	"armenia":                  "AM",
	"азербайджан":              "AZ",
	"azerbaijan":               "AZ",
	"узбекистан":               "UZ",
	"uzbekistan":               "UZ",
	"вьетнам":                  "VN",
	"vietnam":                  "VN",
	"индонезия":                "ID",
	"indonesia":                "ID",
	"филиппины":                "PH",
	"philippines":              "PH",
	"малайзия":                 "MY",
	"malaysia":                 "MY",
	"сингапур":                 "SG",
	"singapore":                "SG",
	"юар":                      "ZA",
	"south africa":             "ZA",
	"колумбия":                 "CO",
	"colombia":                 "CO",
	"чили":                     "CL",
	"chile":                    "CL",
	"перу":                     "PE",
	"peru":                     "PE",
	"switzerland":              "CH",
	"австрия":                  "AT",
	"austria":                  "AT",
}

var (
	nonSlugChars  = regexp.MustCompile(`[^a-zа-я0-9]+`)
	listSeparator = regexp.MustCompile(`[,/]`)
)

func NormalizeText(value string) string {
	collapsed := strings.ToLower(strings.ReplaceAll(value, "ё", "е"))
	return strings.Join(strings.Fields(collapsed), " ")
}

var genreAliasesNormalized = normalizeAliasKeys(genreAliases)
var countryAliasesNormalized = normalizeAliasKeys(countryAliases)

func normalizeAliasKeys(source map[string]string) map[string]string {
	normalized := make(map[string]string, len(source))
	for key, value := range source {
		normalized[NormalizeText(key)] = value
	}
	return normalized
}

func CanonicalGenre(raw string) string {
	normalized := NormalizeText(raw)
	if alias, ok := genreAliasesNormalized[normalized]; ok {
		return alias
	}
	spaced := strings.Join(strings.Fields(strings.NewReplacer("-", " ", "_", " ").Replace(normalized)), " ")
	if alias, ok := genreAliasesNormalized[spaced]; ok {
		return alias
	}
	return strings.Trim(nonSlugChars.ReplaceAllString(normalized, "-"), "-")
}

func CanonicalCountry(raw string) string {
	normalized := NormalizeText(raw)
	if code, ok := countryAliasesNormalized[normalized]; ok {
		return code
	}
	spaced := strings.Join(strings.Fields(strings.NewReplacer("-", " ", "_", " ").Replace(normalized)), " ")
	if code, ok := countryAliasesNormalized[spaced]; ok {
		return code
	}
	return strings.ToUpper(normalized)
}

func SplitList(values []string) []string {
	parts := []string{}
	for _, value := range values {
		for _, part := range listSeparator.Split(value, -1) {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				parts = append(parts, trimmed)
			}
		}
	}
	return parts
}

func SplitComma(value *string) []string {
	if value == nil {
		return []string{}
	}
	return UniqueStrings(SplitList([]string{*value}))
}

func UniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	unique := []string{}
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		unique = append(unique, value)
	}
	return unique
}

var ageRatingAliases = map[string]string{
	"G": "0+", "PG": "6+", "PG-13": "12+", "R": "16+", "NC-17": "18+",
	"TV-Y": "0+", "TV-Y7": "6+", "TV-G": "0+", "TV-PG": "6+", "TV-14": "12+", "TV-MA": "18+",
}

func NormalizeAgeRating(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	if mapped, ok := ageRatingAliases[strings.ToUpper(trimmed)]; ok {
		return &mapped
	}
	return &trimmed
}

func KodikAgeRating(minimalAge float64, mpaa string) *string {
	if minimalAge > 0 {
		value := strconv.Itoa(int(minimalAge)) + "+"
		return &value
	}
	return NormalizeAgeRating(mpaa)
}

func CanonicalGenres(values []string) []string {
	split := SplitList(values)
	genres := make([]string, 0, len(split))
	for _, value := range split {
		genres = append(genres, CanonicalGenre(value))
	}
	return UniqueStrings(genres)
}

func NormalizedGenres(values []string) []string {
	cleaned := make([]string, 0, len(values))
	for _, value := range values {
		if canonical, ok := CanonicalTerm(value); ok {
			cleaned = append(cleaned, canonical)
		}
	}
	slices.Sort(cleaned)
	return UniqueStrings(cleaned)
}

func CanonicalCountries(values []string) []string {
	split := SplitList(values)
	countries := make([]string, 0, len(split))
	for _, value := range split {
		countries = append(countries, CanonicalCountry(value))
	}
	return UniqueStrings(countries)
}

func NormalizeStudios(values []string) []string {
	studios := make([]string, 0, len(values))
	for _, value := range values {
		studios = append(studios, strings.TrimSpace(value))
	}
	return UniqueStrings(studios)
}

var (
	multiSpace  = regexp.MustCompile(`[ \t]{2,}`)
	spaceBefore = regexp.MustCompile(`\s+([,.;:!?])`)
)

func CleanText(value *string) *string {
	if value == nil {
		return nil
	}
	text := strings.TrimSpace(strings.ReplaceAll(*value, "\r\n", "\n"))
	text = strings.ReplaceAll(text, "]", "")
	text = multiSpace.ReplaceAllString(text, " ")
	text = spaceBefore.ReplaceAllString(text, "$1")
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	return &text
}

func NormalizeStatus(value *string) *Status {
	if value == nil {
		return nil
	}
	switch NormalizeText(*value) {
	case "ongoing", "airing", "в эфире", "онгоинг":
		return jsonx.Ptr(StatusOngoing)
	case "released", "completed", "завершен", "вышел":
		return jsonx.Ptr(StatusReleased)
	case "anons", "announced", "анонс", "анонсирован":
		return jsonx.Ptr(StatusAnons)
	}
	return nil
}

func AllohaKind(categoryID *float64, countries []string) Kind {
	id := 0.0
	if categoryID != nil {
		id = *categoryID
	}
	switch {
	case id == 3 || id == 4:
		return KindAnime
	case id == 6:
		return KindDorama
	case id == 2:
		if koreanPrimary(countries) {
			return KindDorama
		}
		return KindTV
	case id == 5:
		return KindTV
	}
	return KindMovie
}

func KodikKind(value *string, countries []string) Kind {
	normalized := ""
	if value != nil {
		normalized = strings.ToLower(*value)
	}
	switch {
	case strings.Contains(normalized, "anime"):
		return KindAnime
	case strings.Contains(normalized, "dorama"):
		return KindDorama
	case strings.Contains(normalized, "movie"), strings.Contains(normalized, "documentary"):
		return KindMovie
	case strings.Contains(normalized, "serial") && koreanPrimary(countries):
		return KindDorama
	}
	return KindTV
}

// Dorama is Korean drama, not any series that happens to list Korea as a
// co-production country (Avatar, Star vs. the Forces of Evil are US animation).
func koreanPrimary(countries []string) bool {
	return len(countries) > 0 && countries[0] == "KR"
}

func ToISODate(value *string) *string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	raw := *value
	if !strings.Contains(raw, "T") {
		raw = strings.Replace(raw, " ", "T", 1) + "Z"
	}
	moment, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		moment, err = time.Parse(time.RFC3339, raw)
	}
	if err != nil {
		moment, err = time.Parse("2006-01-02T15:04:05", raw)
	}
	if err != nil {
		return nil
	}
	text := moment.UTC().Format(isoLayout)
	return &text
}

func NowISO() string {
	return time.Now().UTC().Format(isoLayout)
}

func EpochISO() string {
	return time.Unix(0, 0).UTC().Format(isoLayout)
}

func NormalizeAlloha(raw alloha.RawItem) (*Payload, bool) {
	tokenMovie := trimmedString(raw.TokenMovie)
	kpID, kpOK := raw.KinopoiskID.Positive()
	imdbID := trimmedString(raw.IMDBID)
	tmdbID, tmdbOK := raw.TMDBID.Positive()

	if tokenMovie == nil && !kpOK && imdbID == nil && !tmdbOK {
		return nil, false
	}

	name := firstFilled(trimmedString(raw.Name), trimmedString(raw.OriginalName))
	if name == "" {
		return nil, false
	}

	categoryID := allohaCategoryID(raw)
	countries := CanonicalCountries(textToList(raw.Country))
	kind := AllohaKind(categoryID, countries)

	key := allohaKey(tokenMovie, kpID, kpOK, imdbID, tmdbID, tmdbOK)

	seasonNumbers := numericMapKeys(raw.Seasons)
	lastSeason, lastSeasonOK := raw.LastSeason.Positive()
	if !lastSeasonOK {
		if max, ok := maxValue(seasonNumbers); ok {
			lastSeason, lastSeasonOK = max, true
		} else {
			lastSeason, lastSeasonOK = raw.SeasonsCount.Positive()
		}
	}
	lastEpisode, lastEpisodeOK := raw.LastEpisode.Positive()

	data := &AllohaSnapshot{
		TokenMovie:   tokenMovie,
		Name:         name,
		OriginalName: trimmedString(raw.OriginalName),
		Year:         yearOf(raw.Year),
		CategoryID:   categoryID,
		Genres:       CanonicalGenres(textToList(raw.Genre)),
		Countries:    countries,
		Poster:       raw.Poster,
		Quality:      trimmedString(raw.Quality),
		Translation:  trimmedString(raw.Translation),
		Description:  CleanText(raw.Description),
		Ratings: Metrics{
			KP:   positivePtr(raw.RatingKP),
			IMDB: positivePtr(raw.RatingIMDB),
		},
		LastSeason:  numberPtr(lastSeason, lastSeasonOK),
		LastEpisode: numberPtr(lastEpisode, lastEpisodeOK),
		KPID:        numberPtr(kpID, kpOK),
		IMDBID:      imdbID,
		TMDBID:      numberPtr(tmdbID, tmdbOK),
		Date:        ToISODate(raw.Date),
	}

	return &Payload{Provider: "alloha", Key: key, Kind: kind, Alloha: data}, true
}

func NormalizeKodik(raw kodik.RawItem) (*Payload, bool) {
	if raw.ID == nil || *raw.ID == "" {
		return nil, false
	}
	id := *raw.ID

	material := raw.MaterialData
	if material == nil {
		material = &kodik.MaterialData{}
	}

	kpID, kpOK := raw.KinopoiskID.Positive()
	imdbID := trimmedString(raw.IMDBID)
	shikimoriID, shikimoriOK := raw.ShikimoriID.Positive()
	countries := CanonicalCountries(nonNil(material.Countries))
	kind := KodikKind(raw.Type, countries)

	title := firstFilled(
		trimmedString(raw.Title),
		trimmedString(material.Title),
		trimmedString(material.AnimeTitle),
	)
	if title == "" {
		return nil, false
	}

	key := kodikKeyFor(id, shikimoriID, shikimoriOK, kpID, kpOK, imdbID)

	allGenres := material.AllGenres
	if allGenres == nil {
		allGenres = material.Genres
	}
	genreValues := slices.Concat(
		nonNil(material.Genres),
		nonNil(allGenres),
		nonNil(material.AnimeGenres),
		nonNil(material.MyDramaListTags),
	)
	genres, tags := SplitTerms(CanonicalTerms(genreValues))

	quality := trimmedString(raw.Quality)
	episodesCount, episodesCountOK := raw.EpisodesCount.Positive()
	lastSeason, lastSeasonOK := raw.LastSeason.Positive()
	lastEpisode, lastEpisodeOK := raw.LastEpisode.Positive()
	updatedAt := ToISODate(raw.UpdatedAt)

	ratings := Metrics{KP: positivePtr(material.KinopoiskRating), IMDB: positivePtr(material.IMDBRating)}
	votes := Metrics{KP: positivePtr(material.KinopoiskVotes), IMDB: positivePtr(material.IMDBVotes)}
	if kind == KindAnime {
		ratings.Shikimori = positivePtr(material.ShikimoriRating)
		votes.Shikimori = positivePtr(material.ShikimoriVotes)
	}
	if kind == KindDorama {
		ratings.MyDramaList = positivePtr(material.MyDramaListRating)
		votes.MyDramaList = positivePtr(material.MyDramaListVotes)
	}

	minimalAge, _ := material.MinimalAge.Positive()
	poster := firstNonNil(material.AnimePosterURL, material.PosterURL)
	description := firstNonNil(material.AnimeDescription, material.Description)
	status := firstNonNil(material.AnimeStatus, material.AllStatus)
	titleOriginal := firstNonNil(trimmedString(raw.TitleOrig), trimmedString(material.TitleEN))
	episodesTotal, episodesTotalOK := material.EpisodesTotal.Positive()

	data := &KodikSnapshot{
		ID:            id,
		Title:         title,
		TitleOriginal: titleOriginal,
		Year:          yearOf(raw.Year),
		Type:          stringOr(raw.Type, "unknown"),
		Poster:        poster,
		Description:   CleanText(description),
		Genres:        genres,
		Tags:          tags,
		Countries:     countries,
		Studios:       NormalizeStudios(material.AnimeStudios),
		AgeRating:     KodikAgeRating(minimalAge, derefString(material.RatingMPAA)),
		Status:        NormalizeStatus(status),
		Ratings:       ratings,
		Votes:         votes,
		KPID:          numberPtr(kpID, kpOK),
		IMDBID:        imdbID,
		LastSeason:    numberPtr(lastSeason, lastSeasonOK),
		LastEpisode:   numberPtr(lastEpisode, lastEpisodeOK),
		EpisodesTotal: numberPtr(episodesTotal, episodesTotalOK),
		CreatedAt:     ToISODate(raw.CreatedAt),
		UpdatedAt:     updatedAt,
		Playable:      raw.Link != nil && *raw.Link != "",
		Translations:  []KodikTranslationSnapshot{},
	}

	if kind == KindAnime {
		data.ShikimoriID = numberPtr(shikimoriID, shikimoriOK)
	}
	if translation := kodikTranslation(raw.Translation, quality,
		numberPtr(episodesCount, episodesCountOK),
		numberPtr(lastSeason, lastSeasonOK),
		numberPtr(lastEpisode, lastEpisodeOK),
		updatedAt); translation != nil {
		data.Translations = append(data.Translations, *translation)
	}

	return &Payload{Provider: "kodik", Key: key, Kind: kind, Kodik: data}, true
}

func kodikTranslation(
	translation *kodik.Translation,
	quality *string,
	episodesCount, lastSeason, lastEpisode *float64,
	updatedAt *string,
) *KodikTranslationSnapshot {
	if translation == nil {
		return nil
	}

	if translation.Text != nil {
		return &KodikTranslationSnapshot{
			Title:         translation.Text,
			Quality:       quality,
			EpisodesCount: episodesCount,
			LastSeason:    lastSeason,
			LastEpisode:   lastEpisode,
			UpdatedAt:     updatedAt,
		}
	}

	return &KodikTranslationSnapshot{
		ID:            translation.ID,
		Title:         translation.Title,
		Type:          translation.Type,
		Quality:       quality,
		EpisodesCount: episodesCount,
		LastSeason:    lastSeason,
		LastEpisode:   lastEpisode,
		UpdatedAt:     updatedAt,
	}
}

func allohaCategoryID(raw alloha.RawItem) *float64 {
	if raw.CategoryID.OK {
		return jsonx.Ptr(raw.CategoryID.Value)
	}
	if raw.Category.OK {
		return jsonx.Ptr(raw.Category.Value)
	}
	return nil
}

func allohaKey(tokenMovie *string, kpID float64, kpOK bool, imdbID *string, tmdbID float64, tmdbOK bool) string {
	switch {
	case kpOK:
		return KpKey(kpID)
	case imdbID != nil:
		return ImdbKey(*imdbID)
	case tmdbOK:
		return TmdbKey(tmdbID)
	default:
		return AllohaKey(*tokenMovie)
	}
}

func kodikKeyFor(id string, shikimoriID float64, shikimoriOK bool, kpID float64, kpOK bool, imdbID *string) string {
	switch {
	case shikimoriOK:
		return ShikimoriKey(shikimoriID)
	case kpOK:
		return KpKey(kpID)
	case imdbID != nil:
		return ImdbKey(*imdbID)
	default:
		return KodikKey(id)
	}
}

func textToList(value *string) []string {
	if value == nil {
		return nil
	}
	return []string{*value}
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func trimmedString(value *string) *string {
	if value == nil {
		return nil
	}
	text := strings.TrimSpace(*value)
	if text == "" {
		return nil
	}
	return &text
}

func stringOr(value *string, fallback string) string {
	if value == nil || *value == "" {
		return fallback
	}
	return *value
}

func firstFilled(values ...*string) string {
	for _, value := range values {
		if value != nil && *value != "" {
			return *value
		}
	}
	return ""
}

func numberPtr(value float64, ok bool) *float64 {
	if !ok {
		return nil
	}
	return jsonx.Ptr(value)
}

func positivePtr(value jsonx.Number) *float64 {
	result, ok := value.Positive()
	if !ok {
		return nil
	}
	return jsonx.Ptr(result)
}

func yearOf(value jsonx.Number) *int {
	year, ok := value.Year()
	if !ok {
		return nil
	}
	return &year
}

func numericMapKeys[T any](values map[string]T) []float64 {
	numbers := []float64{}
	for key := range values {
		parsed, err := strconv.ParseFloat(key, 64)
		if err != nil || parsed <= 0 {
			continue
		}
		numbers = append(numbers, parsed)
	}
	return numbers
}

func maxValue(values []float64) (float64, bool) {
	if len(values) == 0 {
		return 0, false
	}
	return slices.Max(values), true
}

func KindFromKinopoisk(typeValue string, countries, genres []string) Kind {
	if slices.Contains(genres, "аниме") || strings.Contains(strings.ToUpper(typeValue), "ANIME") {
		return KindAnime
	}
	series := strings.Contains(typeValue, "SERIES") || strings.Contains(typeValue, "SHOW")
	if series && koreanPrimary(countries) {
		return KindDorama
	}
	if series {
		return KindTV
	}
	return KindMovie
}
