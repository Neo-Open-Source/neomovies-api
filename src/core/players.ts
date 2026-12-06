import type { Player } from './domain';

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

const TRANSLATION_RULES: readonly { match: RegExp; rank: number }[] = [
  { match: /дублирован|^дубляж/i, rank: 0 },
  { match: /многоголос/i, rank: 1 },
  { match: /двухголос/i, rank: 2 },
  { match: /одноголос/i, rank: 3 },
  { match: /украин/i, rank: 6 },
  { match: /субтитр/i, rank: 8 },
  { match: /оригинал/i, rank: 9 },
];

function rankTranslation(translation: string): number {
  for (const rule of TRANSLATION_RULES) {
    if (rule.match.test(translation)) return rule.rank;
  }
  return 5;
}

function sortPlayers(players: readonly Player[]): Player[] {
  return [...players].sort((a, b) => {
    const rankA = rankTranslation(a.translation);
    const rankB = rankTranslation(b.translation);
    if (rankA !== rankB) return rankA - rankB;
    return a.translation.localeCompare(b.translation, 'ru');
  });
}

export function orderPlayers(players: readonly Player[]): Player[] {
  const seen = new Set<string>();
  const unique: Player[] = [];
  for (const player of players) {
    const key = `${player.provider}\u0000${player.url}`;
    if (seen.has(key)) continue;
    seen.add(key);
    unique.push(player);
  }
  return sortPlayers(unique);
}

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

type Seasoned = {
  season: number | null;
  episode: number | null;
};

export type PlayerCoverage = {
  seasons: number;
  episodes: number;
};

export function playerCoverage(players: readonly Seasoned[]): PlayerCoverage {
  const seasons = new Set<number>();
  const pairs = new Set<string>();
  for (const player of players) {
    if (player.season === null || player.season <= 0) continue;
    seasons.add(player.season);
    if (player.episode !== null && player.episode > 0) {
      pairs.add(`${player.season}:${player.episode}`);
    }
  }
  return { seasons: seasons.size, episodes: pairs.size };
}

export function coverageIncomplete(
  coverage: PlayerCoverage,
  totalSeasons: number | null,
  totalEpisodes: number | null,
): boolean {
  return (
    (totalSeasons !== null && totalSeasons > coverage.seasons) ||
    (totalEpisodes !== null && totalEpisodes > coverage.episodes)
  );
}

export function needsProviderSeasons(
  players: readonly Seasoned[],
  totalSeasons: number | null,
  totalEpisodes: number | null,
): boolean {
  return coverageIncomplete(playerCoverage(players), totalSeasons, totalEpisodes);
}

export function revealedPlayerUi(url: string): string {
  if (url === '') return '';
  try {
    const parsed = new URL(url);
    if (parsed.hostname.includes('alloha') || parsed.hostname.includes('allarknow')) {
      parsed.searchParams.delete('hidden');
    }
    return parsed.toString();
  } catch {
    return url;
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
