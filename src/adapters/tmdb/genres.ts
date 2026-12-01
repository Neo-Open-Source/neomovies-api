const GENRES: Record<number, string> = {
  28: 'Боевик',
  12: 'Приключения',
  16: 'Мультфильм',
  35: 'Комедия',
  80: 'Криминал',
  99: 'Документальный',
  18: 'Драма',
  10751: 'Семейный',
  14: 'Фэнтези',
  36: 'История',
  10402: 'Музыка',
  9648: 'Детектив',
  10749: 'Мелодрама',
  878: 'Фантастика',
  10770: 'ТВ-фильм',
  53: 'Триллер',
  10752: 'Военный',
  37: 'Вестерн',
  10759: 'Боевик и приключения',
  10762: 'Детский',
  10763: 'Новости',
  10764: 'Реалити-шоу',
  10765: 'Фантастика',
  10766: 'Мыльная опера',
  10767: 'Ток-шоу',
  10768: 'Война и политика',
};

const TV_JUNK = new Set([10763, 10764, 10766, 10767]);

const ALLOWED_LANGUAGES = new Set([
  'en',
  'ru',
  'uk',
  'fr',
  'de',
  'es',
  'it',
  'pt',
  'nl',
  'sv',
  'no',
  'da',
  'fi',
  'pl',
  'cs',
  'sk',
  'hu',
  'ro',
  'el',
  'bg',
  'hr',
  'sr',
  'sl',
  'ca',
  'gl',
  'et',
  'lv',
  'lt',
  'is',
]);

export function genreNames(ids: readonly number[]): string[] {
  return ids.flatMap((id) => {
    const name = GENRES[id];
    return name === undefined || TV_JUNK.has(id) ? [] : [name];
  });
}

const EASTERN_ORIGINS = new Set(['JP', 'KR', 'CN', 'HK', 'TW', 'TH', 'TR', 'IN', 'ID', 'VN']);

export function isAllowedLanguage(language: string): boolean {
  return ALLOWED_LANGUAGES.has(language);
}

export function isEasternOrigin(countries: readonly string[]): boolean {
  return countries.some((country) => EASTERN_ORIGINS.has(country));
}

export function hasTvJunk(ids: readonly number[]): boolean {
  return ids.some((id) => TV_JUNK.has(id));
}
