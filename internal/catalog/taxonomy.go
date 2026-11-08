package catalog

import "strings"

// termCatalog carries the Russian UI name for every canonical slug. The API
// exposes slugs in `genres`/`tags`; `genresRu`/`tagsRu` use these names.
var termCatalog = map[string]string{
	"acting":                  "Актёрское мастерство",
	"aromantic":               "Аромантичность",
	"athletics":               "Лёгкая атлетика",
	"meta":                    "Мета",
	"pov":                     "POV",
	"primarily-teen-cast":     "Преимущественно подростковый состав",
	"restaurant":              "Ресторан",
	"school-club":             "Школьный клуб",
	"trains":                  "Поезда",
	"writing":                 "Писательство",
	"found-family":            "Найденная семья",
	"memory-manipulation":     "Манипуляция памятью",
	"witch":                   "Ведьма",
	"twins":                   "Близнецы",
	"tsundere":                "Цундэрэ",
	"yandere":                 "Яндэрэ",
	"dandere":                 "Дандэрэ",
	"chuunibyou":              "Тюнибё",
	"nekomimi":                "Кошачьи ушки",
	"maid":                    "Горничная",
	"avant-garde":             "Авангард",
	"anthropomorphism":        "Антропоморфизм",
	"video-games":             "Видеоигры",
	"racing":                  "Гонки",
	"urban-fantasy":           "Городское фэнтези",
	"gourmet":                 "Гурман",
	"villainess":              "Злодейка",
	"high-stakes-game":        "Игра с высокими ставками",
	"idols-female":            "Идолы (Жен.)",
	"idols-male":              "Идолы (Муж.)",
	"performing-arts":         "Исполнительское искусство",
	"team-sports":             "Командный спорт",
	"crossdressing":           "Кроссдрессинг",
	"otaku-culture":           "Культура отаку",
	"gender-bender":           "Магическая смена пола",
	"educational":             "Образовательное",
	"organized-crime":         "Организованная преступность",
	"pets":                    "Питомцы",
	"workplace":               "Работа",
	"reverse-harem":           "Реверс-гарем",
	"reincarnation":           "Реинкарнация",
	"romantic-subtext":        "Романтический подтекст",
	"combat-sports":           "Спортивные единоборства",
	"strategy-games":          "Стратегические игры",
	"hentai":                  "Хентай",
	"showbiz":                 "Шоу-бизнес",
	"erotica":                 "Эротика",
	"business":                "Бизнес",
	"adult-life":              "Взрослая жизнь",
	"war":                     "Война",
	"food":                    "Еда",
	"law":                     "Закон",
	"youth":                   "Молодость",
	"sitcom":                  "Ситком",
	"avant-garde-art":         "Авангард",
	"anti-hero":               "Антигерой",
	"archery":                 "Стрельба из лука",
	"denpa":                   "Дэнпа",
	"female-protagonist":      "Женщина-протагонист",
	"male-protagonist":        "Мужчина-протагонист",
	"guns":                    "Огнестрельное оружие",
	"henshin":                 "Хэнсин",
	"kuudere":                 "Куудэрэ",
	"lgbtq-themes":            "ЛГБТК+ темы",
	"mixed-media":             "Медиамикс",
	"philosophy":              "Философия",
	"primarily-female-cast":   "Преимущественно женский состав",
	"primarily-male-cast":     "Преимущественно мужской состав",
	"spearplay":               "Копейный бой",
	"swordplay":               "Фехтование",
	"urban":                   "Город",
	"ensemble-cast":           "Ансамблевый состав",
	"tragedy":                 "Трагедия",
	"revenge":                 "Месть",
	"betrayal":                "Предательство",
	"friendship":              "Дружба",
	"teamwork":                "Командная работа",
	"gore":                    "Гор",
	"ghosts":                  "Призраки",
	"monsters":                "Монстры",
	"dragons":                 "Драконы",
	"elves":                   "Эльфы",
	"gods":                    "Боги",
	"pirates":                 "Пираты",
	"police":                  "Полиция",
	"mafia":                   "Мафия",
	"yakuza":                  "Якудза",
	"espionage":               "Шпионаж",
	"terrorism":               "Терроризм",
	"apocalypse":              "Апокалипсис",
	"pandemic":                "Пандемия",
	"disaster":                "Катастрофа",
	"aliens":                  "Пришельцы",
	"artificial-intelligence": "Искусственный интеллект",
	"androids":                "Андроиды",
	"virtual-reality":         "Виртуальная реальность",
	"virtual-world":           "Виртуальный мир",
	"parallel-world":          "Параллельный мир",
	"time-manipulation":       "Управление временем",
	"steampunk":               "Стимпанк",
	"idol":                    "Идолы",
	"band":                    "Музыкальная группа",
	"college":                 "Колледж",
	"adulthood":               "Взрослая жизнь",
	"parenthood":              "Родительство",
	"pregnancy":               "Беременность",
	"adoption":                "Усыновление",
	"divorce":                 "Развод",
	"bullying":                "Травля",
	"mental-health":           "Психическое здоровье",
	"disability":              "Инвалидность",
	"death":                   "Смерть",
	"grief":                   "Скорбь",
	"memory":                  "Память",
	"identity":                "Идентичность",
	"gambling":                "Азартные игры",
	"cooking":                 "Кулинария",
	"fashion":                 "Мода",
	"photography":             "Фотография",
	"journalism":              "Журналистика",
	"teaching":                "Преподавание",
	"science":                 "Наука",
	"religion":                "Религия",
	"folklore":                "Фольклор",
	"asexual":                 "Асексуальность",
	"bisexual":                "Бисексуальность",
	"transgender":             "Трансгендерность",
	"polyamorous":             "Полиамория",
	"bl":                      "BL",
	"gl":                      "GL",
	"action":                  "Боевик",
	"adventure":               "Приключения",
	"animation":               "Анимация",
	"biography":               "Биография",
	"ceremony":                "Церемония",
	"comedy":                  "Комедия",
	"concert":                 "Концерт",
	"crime":                   "Криминал",
	"documentary":             "Документальный",
	"drama":                   "Драма",
	"family":                  "Семейный",
	"fantasy":                 "Фэнтези",
	"game":                    "Игра",
	"history":                 "История",
	"horror":                  "Ужасы",
	"kids":                    "Детский",
	"military":                "Военный",
	"musical":                 "Мюзикл",
	"music":                   "Музыка",
	"mystery":                 "Детектив",
	"news":                    "Новости",
	"noir":                    "Нуар",
	"reality":                 "Реальное ТВ",
	"romance":                 "Романтика",
	"sci-fi":                  "Фантастика",
	"short":                   "Короткометражка",
	"sport":                   "Спорт",
	"talk-show":               "Ток-шоу",
	"thriller":                "Триллер",
	"western":                 "Вестерн",
	"adult":                   "Для взрослых",
	"adult-characters":        "Взрослые персонажи",
	"award-winning":           "Удостоено наград",
	"boarding-school":         "Школа-интернат",
	"cgdct":                   "Милые девочки занимаются милыми делами",
	"child-care":              "Забота о детях",
	"coming-of-age":           "Взросление",
	"cyberpunk":               "Киберпанк",
	"delinquents":             "Хулиганы",
	"demons":                  "Демоны",
	"dystopia":                "Антиутопия",
	"ecchi":                   "Этти",
	"gag-humor":               "Гэг-юмор",
	"harem":                   "Гарем",
	"isekai":                  "Исэкай",
	"iyashikei":               "Иясикэй",
	"josei":                   "Дзёсэй",
	"kodomo":                  "Кодомо",
	"love-triangle":           "Любовный треугольник",
	"magic":                   "Магия",
	"mahou-shoujo":            "Махо-сёдзё",
	"martial-arts":            "Боевые искусства",
	"mecha":                   "Меха",
	"medicine":                "Медицина",
	"mythology":               "Мифология",
	"ninja":                   "Ниндзя",
	"parody":                  "Пародия",
	"politics":                "Политика",
	"post-apocalyptic":        "Постапокалипсис",
	"psychological":           "Психологическое",
	"robots":                  "Роботы",
	"samurai":                 "Самураи",
	"school":                  "Школа",
	"seinen":                  "Сэйнэн",
	"shoujo":                  "Сёдзё",
	"shoujo-ai":               "Сёдзё-ай",
	"shounen":                 "Сёнэн",
	"shounen-ai":              "Сёнэн-ай",
	"slice-of-life":           "Повседневность",
	"space":                   "Космос",
	"super-power":             "Сверхспособности",
	"superhero":               "Супергерои",
	"supernatural":            "Сверхъестественное",
	"survival":                "Выживание",
	"time-travel":             "Путешествие во времени",
	"vampires":                "Вампиры",
	"violence":                "Жестокость",
	"visual-arts":             "Изобразительное искусство",
	"yaoi":                    "Яой",
	"yuri":                    "Юри",
}

var genreSlugs = map[string]bool{
	"action": true, "adventure": true, "animation": true, "biography": true,
	"ceremony": true, "comedy": true, "concert": true, "crime": true,
	"documentary": true, "drama": true, "family": true, "fantasy": true,
	"game": true, "history": true, "horror": true, "kids": true, "military": true,
	"musical": true, "music": true, "mystery": true, "news": true, "noir": true,
	"reality": true, "romance": true, "sci-fi": true, "short": true, "sport": true,
	"talk-show": true, "thriller": true, "western": true, "adult": true,
}

var termAliases = buildTermAliases()

func buildTermAliases() map[string]string {
	aliases := make(map[string]string, len(genreAliases)+len(termCatalog))
	extraAliases := map[string]string{
		"военное":                "military",
		"детское":                "kids",
		"психология":             "psychological",
		"психологическое":        "psychological",
		"супер сила":             "super-power",
		"любовный многоугольник": "love-triangle",
		"восточные единоборства": "martial-arts",
		"реальное тв":            "reality",
		"тайна":                  "mystery",
		"фильм-нуар":             "noir",
		"махо-сёдзё":             "mahou-shoujo",
		"сёдзё-ай":               "shoujo-ai",
		"сёнен-ай":               "shounen-ai",
		"дзёсей":                 "josei",
	}
	for key, value := range extraAliases {
		aliases[NormalizeText(key)] = value
	}
	for key, value := range genreAliases {
		aliases[NormalizeText(key)] = value
	}
	for slug, name := range termCatalog {
		aliases[NormalizeText(name)] = slug
	}
	return aliases
}

func CanonicalTerm(value string) (string, bool) {
	normalized := NormalizeText(value)
	if normalized == "" {
		return "", false
	}
	if alias, ok := termAliases[normalized]; ok {
		return alias, alias != ""
	}
	spaced := strings.Join(strings.Fields(strings.NewReplacer("-", " ", "_", " ").Replace(normalized)), " ")
	if alias, ok := termAliases[spaced]; ok {
		return alias, alias != ""
	}
	slug := strings.Trim(nonSlugChars.ReplaceAllString(normalized, "-"), "-")
	return slug, slug != ""
}

func SplitTerms(terms []string) ([]string, []string) {
	genres, tags := []string{}, []string{}
	for _, term := range terms {
		if IsGenreSlug(term) {
			genres = append(genres, term)
			continue
		}
		tags = append(tags, term)
	}
	return genres, tags
}

func CanonicalTerms(values []string) []string {
	terms := make([]string, 0, len(values))
	for _, value := range values {
		if slug, ok := CanonicalTerm(value); ok && !slicesContains(terms, slug) {
			terms = append(terms, slug)
		}
	}
	return terms
}

func LocalizedNames(slugs []string) []string {
	names := make([]string, 0, len(slugs))
	for _, slug := range slugs {
		if name, ok := termCatalog[slug]; ok && name != "" {
			names = append(names, name)
		}
	}
	return names
}

func IsGenreSlug(slug string) bool {
	return genreSlugs[slug]
}

func slicesContains(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}
