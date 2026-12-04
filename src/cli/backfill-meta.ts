import pLimit from 'p-limit';
import { SERIES_STATUS } from '../adapters/tmdb/backdrops';
import { localSql } from '../adapters/libsql/client';
import { loadEnvFile, optional } from './env';

// Fills age ratings, aliases and localized names for catalog titles that came
// from provider lists without them. TMDB keeps certifications per country and
// alternative titles per release, so one request per title covers both.
//
// Usage: npm run backfill:meta -- [--limit=1000] [--concurrency=16] [--all]

loadEnvFile();

const args = new Map(
  process.argv.slice(2).map((arg) => {
    const [key, value] = arg.replace(/^--/, '').split('=');
    return [key ?? '', value ?? '1'];
  }),
);
const apiKey = optional('TMDB_API_KEY') ?? '';
const token = optional('TMDB_ACCESS_TOKEN') ?? '';
const dbPath = optional('LOCAL_DB') ?? 'catalog.db';
const limit = Number.parseInt(args.get('limit') ?? '100000', 10);
const concurrency = Number.parseInt(args.get('concurrency') ?? '16', 10);
const all = args.has('all');

if (apiKey === '' && token === '') {
  console.error(JSON.stringify({ error: 'TMDB_API_KEY or TMDB_ACCESS_TOKEN is required' }));
  process.exit(1);
}

const sql = localSql(dbPath);
await sql.execute('PRAGMA busy_timeout = 15000');

const CERT_AGES: Record<string, string> = {
  '18': '18+',
  '18+': '18+',
  R: '18+',
  'NC-17': '18+',
  'TV-MA': '18+',
  '16': '16+',
  '16+': '16+',
  'TV-14': '16+',
  '15': '16+',
  MA15: '16+',
  '12': '12+',
  '12+': '12+',
  'PG-13': '12+',
  '14': '12+',
  '14+': '12+',
  '6': '6+',
  '6+': '6+',
  PG: '6+',
  '0': '0+',
  '0+': '0+',
  G: '0+',
  'TV-G': '0+',
  'TV-Y': '0+',
  'TV-Y7': '6+',
};

type AltTitle = { title?: string; iso_3166_1?: string };
type ReleaseDate = { certification?: string };
type ReleaseCountry = { iso_3166_1?: string; release_dates?: ReleaseDate[] };
type RatingCountry = { iso_3166_1?: string; rating?: string };

type TmdbMeta = {
  alternative_titles?: { titles?: AltTitle[]; results?: AltTitle[] };
  content_ratings?: { results?: RatingCountry[] };
  release_dates?: { results?: ReleaseCountry[] };
  status?: string;
  number_of_seasons?: number;
  number_of_episodes?: number;
};

function normalizeCertificate(raw: string | undefined): string | null {
  if (raw === undefined) return null;
  const clean = raw.trim().toUpperCase();
  if (clean === '') return null;
  return CERT_AGES[clean] ?? null;
}

function pickCertification(kind: 'movie' | 'tv', meta: TmdbMeta): string | null {
  const countries =
    kind === 'tv'
      ? (meta.content_ratings?.results ?? []).map((item) => ({
          code: item.iso_3166_1 ?? '',
          rating: item.rating ?? '',
        }))
      : (meta.release_dates?.results ?? []).map((item) => ({
          code: item.iso_3166_1 ?? '',
          rating:
            (item.release_dates ?? []).find((entry) => (entry.certification ?? '') !== '')
              ?.certification ?? '',
        }));
  const order = ['RU', 'UA', 'BY', 'KZ', 'US', 'GB', 'DE'];
  for (const code of order) {
    const found = countries.find((item) => item.code === code && item.rating !== '');
    const normalized = normalizeCertificate(found?.rating);
    if (normalized !== null) return normalized;
  }
  for (const item of countries) {
    const normalized = normalizeCertificate(item.rating);
    if (normalized !== null) return normalized;
  }
  return null;
}

function pickAliases(meta: TmdbMeta, title: string, original: string | null): string[] {
  const list = meta.alternative_titles?.titles ?? meta.alternative_titles?.results ?? [];
  const seen = new Set([title.toLowerCase(), (original ?? '').toLowerCase()]);
  const result: string[] = [];
  for (const item of list) {
    const value = (item.title ?? '').trim();
    if (value === '' || seen.has(value.toLowerCase())) continue;
    seen.add(value.toLowerCase());
    result.push(value);
    if (result.length >= 12) break;
  }
  return result;
}

async function fetchMeta(kind: 'movie' | 'tv', id: number): Promise<TmdbMeta | null> {
  const query = new URLSearchParams({
    language: 'ru-RU',
    append_to_response: 'alternative_titles,content_ratings,release_dates',
  });
  if (apiKey !== '') query.set('api_key', apiKey);
  const headers: Record<string, string> = {};
  if (token !== '') headers.Authorization = `Bearer ${token}`;
  try {
    const response = await fetch(
      `https://api.themoviedb.org/3/${kind}/${id}?${query.toString()}`,
      { headers, signal: AbortSignal.timeout(15_000) },
    );
    if (!response.ok) return null;
    return (await response.json()) as TmdbMeta;
  } catch {
    return null;
  }
}

const rows = await sql.execute({
  sql: `SELECT id, kind, title, original_title, age_rating, aliases, json_extract(external_ids, '$.tmdb') AS tmdb
        FROM media
        WHERE library='neowatch' AND visible=1
          AND json_extract(external_ids, '$.tmdb') IS NOT NULL
          ${all ? '' : "AND (age_rating IS NULL OR json_array_length(aliases)=0)"}
        ORDER BY id
        LIMIT ?`,
  args: [limit],
});

const limitFn = pLimit(concurrency);
let done = 0;
let ages = 0;
let aliasRows = 0;
let ongoing = 0;
let failed = 0;

const started = Date.now();

type MetaPatch = {
  age: string | null;
  aliases: readonly string[];
  status: string | null;
  totalSeasons: number | null;
  totalEpisodes: number | null;
};

async function writeMeta(id: number, patch: MetaPatch): Promise<void> {
  const aliases = JSON.stringify(patch.aliases);
  for (let attempt = 0; ; attempt += 1) {
    try {
      await sql.execute({
        sql: `UPDATE media
              SET age_rating=COALESCE(?, age_rating),
                  aliases=CASE WHEN json_array_length(aliases)=0 AND ?<>'[]' THEN ? ELSE aliases END,
                  status=COALESCE(?, status),
                  total_seasons=COALESCE(?, total_seasons),
                  total_episodes=COALESCE(?, total_episodes)
              WHERE id=?`,
        args: [
          patch.age,
          aliases,
          aliases,
          patch.status,
          patch.totalSeasons,
          patch.totalEpisodes,
          id,
        ],
      });
      return;
    } catch (error) {
      if (attempt >= 4 || !String(error).includes('SQLITE_BUSY')) throw error;
      await new Promise((resolve) => setTimeout(resolve, 150 * (attempt + 1)));
    }
  }
}

await Promise.all(
  rows.rows.map((row) =>
    limitFn(async () => {
      const id = Number(row.id);
      const kind = row.kind === 'tv' ? 'tv' : 'movie';
      const tmdb = Number(row.tmdb);
      if (!Number.isFinite(id) || !Number.isFinite(tmdb)) return;
      const meta = await fetchMeta(kind, tmdb);
      if (meta === null) {
        failed += 1;
        return;
      }
      const age = pickCertification(kind, meta);
      const aliases = pickAliases(meta, String(row.title ?? ''), (row.original_title as string | null) ?? null);
      const previousAliases = String(row.aliases ?? '[]');
      const status = kind === 'tv' ? (SERIES_STATUS[meta.status ?? ''] ?? null) : null;
      const totalSeasons =
        kind === 'tv' && (meta.number_of_seasons ?? 0) > 0 ? (meta.number_of_seasons as number) : null;
      const totalEpisodes =
        kind === 'tv' && (meta.number_of_episodes ?? 0) > 0 ? (meta.number_of_episodes as number) : null;

      if (age !== null) ages += 1;
      if (aliases.length > 0 && previousAliases === '[]') aliasRows += 1;
      if (status === 'ongoing') ongoing += 1;

      if (age === null && aliases.length === 0 && status === null) return;
      await writeMeta(id, { age, aliases, status, totalSeasons, totalEpisodes });
      done += 1;
      if (done % 250 === 0) {
        const rate = done / Math.max(1, (Date.now() - started) / 1000);
        console.log(JSON.stringify({ done, total: rows.rows.length, rate: rate.toFixed(1) }));
      }
    }),
  ),
);

console.log(
  JSON.stringify({
    examined: rows.rows.length,
    updated: done,
    ages,
    aliases: aliasRows,
    ongoing,
    failed,
    seconds: Math.round((Date.now() - started) / 1000),
  }),
);
