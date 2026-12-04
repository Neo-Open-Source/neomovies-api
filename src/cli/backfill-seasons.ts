import pLimit from 'p-limit';
import { localSql } from '../adapters/libsql/client';
import { apply, type Stmt } from '../adapters/libsql/write/sql';
import { PLAYER_INSERT } from '../adapters/libsql/write/statements';
import { canonicalTranslation } from '../core/players';
import { loadEnvFile, optional } from './env';

// Usage: npm run backfill:seasons -- [--limit=1000] [--concurrency=6] [--ids=1,2]

loadEnvFile();

const startedAt = Date.now();
const args = new Map(
  process.argv.slice(2).map((arg) => {
    const [key, value] = arg.replace(/^--/, '').split('=');
    return [key ?? '', value ?? '1'];
  }),
);
const limit = Number.parseInt(args.get('limit') ?? '100000', 10);
const concurrency = Number.parseInt(args.get('concurrency') ?? '6', 10);
const ids = (args.get('ids') ?? '')
  .split(',')
  .filter((id) => id !== '')
  .map(Number);

const REFERER = 'https://ru.yummyani.me/';
const USER_AGENT =
  'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36';

type FileEntry = { season: number; episode: number; translation: string; translationId: number };
type RawEntry = { id_translation?: number; translation?: string };
type RawList = { type?: string; all?: Record<string, Record<string, Record<string, RawEntry>>> };

const sql = localSql(optional('LOCAL_DB') ?? 'catalog.db');
await sql.execute('PRAGMA busy_timeout = 15000');

function parseFileList(html: string): FileEntry[] | null {
  const marker = "fileList = JSON.parse('";
  const start = html.indexOf(marker);
  if (start < 0) return null;
  const from = start + marker.length;
  const to = html.indexOf("')", from);
  if (to < 0) return null;
  let parsed: RawList;
  try {
    parsed = JSON.parse(html.slice(from, to)) as RawList;
  } catch {
    return null;
  }
  if (parsed.type !== 'serial' || parsed.all === undefined) return null;
  const files: FileEntry[] = [];
  for (const [seasonKey, episodes] of Object.entries(parsed.all)) {
    const season = Number.parseInt(seasonKey, 10);
    if (!Number.isFinite(season)) continue;
    for (const [episodeKey, translations] of Object.entries(episodes)) {
      const episode = Number.parseInt(episodeKey, 10);
      if (!Number.isFinite(episode)) continue;
      for (const entry of Object.values(translations)) {
        const translationId = Number(entry.id_translation);
        if (!Number.isFinite(translationId)) continue;
        files.push({
          season,
          episode,
          translation: canonicalTranslation(String(entry.translation ?? '')) || 'Озвучка',
          translationId,
        });
      }
    }
  }
  return files;
}

async function fetchFiles(url: string): Promise<FileEntry[] | null> {
  for (let attempt = 1; attempt <= 3; attempt += 1) {
    try {
      const response = await fetch(url, {
        headers: {
          'user-agent': USER_AGENT,
          referer: REFERER,
          'accept-language': 'ru-RU,ru;q=0.9',
        },
        signal: AbortSignal.timeout(30_000),
      });
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      return parseFileList(await response.text());
    } catch {
      if (attempt === 3) return null;
      await new Promise((resolve) => setTimeout(resolve, 400 * attempt));
    }
  }
  return null;
}

function bareUrl(raw: string): string {
  const url = new URL(raw);
  for (const key of ['season', 'episode', 'translation', 'hidden']) url.searchParams.delete(key);
  return url.toString();
}

function playerUrl(raw: string, file: FileEntry): string {
  const url = new URL(raw);
  url.searchParams.set('translation', String(file.translationId));
  url.searchParams.set('season', String(file.season));
  url.searchParams.set('episode', String(file.episode));
  url.searchParams.set('hidden', 'season,episode,translation');
  return url.toString();
}

type Stored = { seasons: number; episodes: number; addedAt: number };

async function storedShape(mediaId: number): Promise<Stored> {
  const result = await sql.execute({
    sql: `SELECT COUNT(DISTINCT season) AS seasons,
                 COUNT(DISTINCT season || ':' || episode) AS episodes,
                 MAX(added_at) AS added
          FROM media_source WHERE media_id=? AND provider='Alloha'`,
    args: [mediaId],
  });
  const row = result.rows[0];
  return {
    seasons: Number(row?.seasons ?? 0),
    episodes: Number(row?.episodes ?? 0),
    addedAt: Number(row?.added ?? 0),
  };
}

const targets = await sql.execute({
  sql: `SELECT s.media_id AS id, MIN(s.url) AS url
        FROM media_source s JOIN media m ON m.id=s.media_id
        WHERE s.provider='Alloha' AND m.visible=1 ${ids.length > 0 ? `AND m.id IN (${ids.join(',')})` : ''}
        GROUP BY s.media_id LIMIT ?`,
  args: [limit],
});

const report = {
  titles: 0,
  fetched: 0,
  replaced: 0,
  deleted: 0,
  inserted: 0,
  failed: 0,
  skipped: 0,
};
const schedule = pLimit(concurrency);

await Promise.all(
  targets.rows.map((row) =>
    schedule(async () => {
      report.titles += 1;
      const mediaId = Number(row.id);
      const raw = String(row.url ?? '');
      if (!raw.startsWith('https://')) {
        report.failed += 1;
        return;
      }
      const files = await fetchFiles(bareUrl(raw));
      if (files === null) {
        report.failed += 1;
        return;
      }
      report.fetched += 1;

      const seasons = [...new Set(files.map((file) => file.season))];
      const episodes = new Set(files.map((file) => `${file.season}:${file.episode}`)).size;
      const stored = await storedShape(mediaId);
      if (seasons.length <= stored.seasons && episodes <= stored.episodes) {
        report.skipped += 1;
        return;
      }

      const stale = `media_id=? AND provider='Alloha' AND (season IS NULL OR season IN (${seasons.join(',')}))`;
      const deleted = await sql.execute({
        sql: `DELETE FROM media_source WHERE ${stale}`,
        args: [mediaId],
      });

      const statements: Stmt[] = [];
      const urls = new Set<string>();
      for (const file of files) {
        const url = playerUrl(raw, file);
        const key = `${file.translation}|${url}`;
        if (urls.has(key)) continue;
        urls.add(key);
        statements.push({
          sql: PLAYER_INSERT,
          args: {
            mediaId,
            provider: 'Alloha',
            translation: file.translation,
            url,
            season: file.season,
            episode: file.episode,
            addedAt: stored.addedAt,
          },
        });
      }
      const written = await apply(sql, statements);
      if (!written.ok) {
        report.failed += 1;
        return;
      }
      report.replaced += 1;
      report.deleted += deleted.rowsAffected;
      report.inserted += urls.size;
    }),
  ),
);

console.log(JSON.stringify({ ...report, seconds: Math.round((Date.now() - startedAt) / 1000) }));
