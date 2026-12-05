import { z } from 'zod';
import type { SeasonFile, SeasonsSource } from '../../core/ports';
import type { Result } from '../../core/result';
import { ok } from '../../core/result';
import { fetchText } from '../http/fetch-json';

export type AllohaSeasonsConfig = {
  referer: string;
  userAgent?: string;
};

const DEFAULT_USER_AGENT =
  'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36';

const MARKER = "fileList = JSON.parse('";

const Entry = z
  .object({
    translation: z.string().catch(''),
    id_translation: z.coerce.number().catch(0),
  })
  .catch({ translation: '', id_translation: 0 });

const List = z
  .object({
    type: z.string().catch(''),
    all: z.record(z.string(), z.record(z.string(), z.record(z.string(), Entry))).catch({}),
  })
  .catch({ type: '', all: {} });

export function parseSeasonFiles(html: string): SeasonFile[] {
  const start = html.indexOf(MARKER);
  if (start < 0) return [];
  const from = start + MARKER.length;
  const to = html.indexOf("')", from);
  if (to < 0) return [];

  let raw: unknown;
  try {
    raw = JSON.parse(html.slice(from, to));
  } catch {
    return [];
  }
  const parsed = List.safeParse(raw);
  if (!parsed.success || parsed.data.type !== 'serial') return [];

  const files: SeasonFile[] = [];
  const seen = new Set<string>();
  for (const [seasonKey, episodes] of Object.entries(parsed.data.all)) {
    const season = Number.parseInt(seasonKey, 10);
    if (!Number.isFinite(season) || season <= 0) continue;
    for (const [episodeKey, translations] of Object.entries(episodes)) {
      const episode = Number.parseInt(episodeKey, 10);
      if (!Number.isFinite(episode) || episode <= 0) continue;
      for (const entry of Object.values(translations)) {
        if (entry.id_translation <= 0) continue;
        const key = `${season}:${episode}:${entry.id_translation}`;
        if (seen.has(key)) continue;
        seen.add(key);
        files.push({
          season,
          episode,
          translation: entry.translation,
          translationId: entry.id_translation,
        });
      }
    }
  }
  return files;
}

export function createAllohaSeasons(config: AllohaSeasonsConfig): SeasonsSource {
  const headers = {
    'user-agent': config.userAgent ?? DEFAULT_USER_AGENT,
    referer: config.referer,
    'accept-language': 'ru-RU,ru;q=0.9',
  };

  return {
    async files(url: string): Promise<Result<SeasonFile[]>> {
      const page = await fetchText(url, { headers, timeoutMs: 30_000, attempts: 2 });
      if (!page.ok) return page;
      return ok(parseSeasonFiles(page.value));
    },
  };
}
