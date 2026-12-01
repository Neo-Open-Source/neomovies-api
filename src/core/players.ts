const TRANSLATION_ALIASES: Record<string, string> = {
  'studio band': 'Студийная Банда',
  studioband: 'Студийная Банда',
  redheadsound: 'Red Head Sound',
  дубляж: 'Дубляж',
  дублированный: 'Дубляж',
  дублированная: 'Дубляж',
  'профессиональный (дублированный)': 'Дубляж',
  'профессиональный (дубляж)': 'Дубляж',
  'профессиональный дубляж': 'Дубляж',
  продубляж: 'Дубляж',
  'русский дубляж': 'Дубляж',
  'профессиональный (многоголосый закадровый)': 'Профессиональный многоголосый',
  'профессиональный многоголосый': 'Профессиональный многоголосый',
  'профессиональный (двухголосый закадровый)': 'Профессиональный двухголосый',
  'профессиональный двухголосый': 'Профессиональный двухголосый',
  'профессиональный (одноголосый закадровый)': 'Профессиональный одноголосый',
  'профессиональный одноголосый': 'Профессиональный одноголосый',
  '(crunchyroll) субтитры': 'Субтитры Crunchyroll',
};

const LEADING_PREFIX = /^(?:озвучка|дубляж)\s+/i;

export function canonicalTranslation(raw: string): string {
  let value = raw.trim();
  if (value === '') return '';
  for (;;) {
    const lower = value.toLocaleLowerCase('ru');
    const alias = TRANSLATION_ALIASES[lower];
    if (alias !== undefined) return alias;
    const stripped = value.replace(LEADING_PREFIX, '').trim();
    if (stripped === '' || stripped === value) return value;
    value = stripped;
  }
}

export function hiddenPlayerUi(url: string): string {
  if (url === '') return '';
  try {
    const parsed = new URL(url);
    if (parsed.hostname.includes('kodik')) {
      parsed.searchParams.set('translations', 'false');
      parsed.searchParams.set('only_season', 'true');
      parsed.searchParams.set('only_episode', 'true');
    } else if (parsed.hostname.includes('alloha') || parsed.hostname.includes('allarknow')) {
      parsed.searchParams.set('hidden', 'season,episode,translation');
    }
    return parsed.toString();
  } catch {
    return url;
  }
}
