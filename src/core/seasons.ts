import type { Player } from './domain';
import { canonicalTranslation, hiddenPlayerUi, playerCoverage } from './players';
import type { Logger, SeasonFile, SeasonsSource, SeasonTarget, Store } from './ports';
import { fail, ok, type Result } from './result';

export type SeasonsConfig = {
  limit: number;
  concurrency: number;
};

export type SeasonsReport = {
  titles: number;
  fetched: number;
  replaced: number;
  skipped: number;
  players: number;
  failures: string[];
};

export type SeasonsDeps = {
  store: Store;
  source: SeasonsSource;
  logger: Logger;
  config: SeasonsConfig;
};

export function barePlayerUrl(raw: string): string {
  const url = new URL(raw);
  for (const key of ['season', 'episode', 'translation', 'hidden']) url.searchParams.delete(key);
  return url.toString();
}

export function seasonPlayers(target: SeasonTarget, files: readonly SeasonFile[]): Player[] {
  const base = barePlayerUrl(target.url);
  const seen = new Set<string>();
  const players: Player[] = [];
  for (const file of files) {
    const url = new URL(base);
    url.searchParams.set('translation', String(file.translationId));
    url.searchParams.set('season', String(file.season));
    url.searchParams.set('episode', String(file.episode));
    const key = `${file.translation}|${url}`;
    if (seen.has(key)) continue;
    seen.add(key);
    players.push({
      provider: 'Alloha',
      translation: canonicalTranslation(file.translation) || 'Озвучка',
      url: hiddenPlayerUi(url.toString()),
      season: file.season,
      episode: file.episode,
      addedAt: target.addedAt,
    });
  }
  return players;
}

export async function runSeasons(deps: SeasonsDeps): Promise<Result<SeasonsReport>> {
  const targets = await deps.store.readSeasonTargets(deps.config.limit);
  if (!targets.ok) return fail(targets.error);
  const list = targets.value;

  const report: SeasonsReport = {
    titles: 0,
    fetched: 0,
    replaced: 0,
    skipped: 0,
    players: 0,
    failures: [],
  };
  let next = 0;

  async function worker(): Promise<void> {
    for (;;) {
      const index = next;
      next += 1;
      const target = list[index];
      if (target === undefined) return;
      report.titles += 1;

      const found = await deps.source.files(barePlayerUrl(target.url));
      if (!found.ok) {
        report.failures.push(`${target.key}: ${found.error}`);
        continue;
      }
      if (found.value.length === 0) {
        report.skipped += 1;
        continue;
      }
      report.fetched += 1;

      const players = seasonPlayers(target, found.value);
      const coverage = playerCoverage(players);
      if (coverage.seasons <= target.seasons && coverage.episodes <= target.episodes) {
        report.skipped += 1;
        continue;
      }

      const saved = await deps.store.replaceSeasonPlayers(target.id, players);
      if (!saved.ok) {
        report.failures.push(`${target.key}: ${saved.error}`);
        continue;
      }
      report.replaced += 1;
      report.players += saved.value;
    }
  }

  await Promise.all(Array.from({ length: Math.max(1, deps.config.concurrency) }, worker));

  if (report.failures.length > 0) {
    deps.logger({
      stage: 'seasons',
      source: 'alloha',
      level: 'warn',
      message: `${report.failures.length} failures`,
    });
  }
  return ok(report);
}
