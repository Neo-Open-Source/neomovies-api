import type { Candidate, ExternalIds, MediaDetail, MediaFormat } from './domain';

export function normalizeTitle(value: string): string {
  return value
    .toLowerCase()
    .replaceAll('ё', 'е')
    .replace(/[^\p{L}\p{N}]+/gu, ' ')
    .trim();
}

export function canonicalKey(ids: ExternalIds, title: string, year: number | null): string {
  if (ids.yani !== null) return `yani_${ids.yani}`;
  if (ids.shikimori !== null) return `shikimori_${ids.shikimori}`;
  if (ids.kp !== null) return `kp_${ids.kp}`;
  if (ids.imdb !== null) return `imdb_${ids.imdb}`;
  if (ids.tmdb !== null) return `tmdb_${ids.tmdb}`;
  const suffix = year === null ? 'unknown' : String(year);
  return `title_${suffix}_${normalizeTitle(title).replaceAll(' ', '-')}`;
}

export function keyPriority(key: string): number {
  const provider = key.split('_')[0] ?? '';
  const order = ['yani', 'shikimori', 'kp', 'imdb', 'tmdb', 'title'];
  const index = order.indexOf(provider);
  return index === -1 ? order.length : index;
}

const FORMATS: Record<string, MediaFormat> = {
  tv: 'TV',
  movie: 'MOVIE',
  ona: 'ONA',
  ova: 'OVA',
  special: 'SPECIAL',
  'short-tv': 'SHORT_TV',
  'short-movie': 'SHORT_MOVIE',
};

export function normalizeFormat(raw: string | null | undefined): MediaFormat | null {
  if (raw === null || raw === undefined) return null;
  return FORMATS[raw.trim().toLowerCase()] ?? null;
}

export function splitCountries(raw: string): string[] {
  const seen = new Set<string>();
  for (const part of raw.split(',')) {
    const value = part.trim();
    if (value !== '') seen.add(value);
  }
  return [...seen];
}

export function imageUrl(
  raw: string | null | undefined,
  base = 'https://shikimori.rip',
): string | null {
  if (raw === null || raw === undefined || raw === '') return null;
  const value = raw.trim();
  if (value.includes('default-poster') || value.includes('missing_') || value.includes('no-photo'))
    return null;
  if (value.startsWith('//')) return `https:${value}`;
  if (value.startsWith('/')) return `${base}${value}`;
  if (value.startsWith('http://') || value.startsWith('https://')) return value;
  return null;
}

export function isVisible(candidate: Candidate, detail: MediaDetail): boolean {
  const hasPlayer = detail.players.some(
    (player) => player.translation.trim() !== '' && player.url.startsWith('https://'),
  );
  if (candidate.poster === null) return false;
  return hasPlayer || candidate.status === 'anons';
}
