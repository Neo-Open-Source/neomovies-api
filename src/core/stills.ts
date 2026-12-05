import type { EpisodeImage } from './domain';
import type { Logger, SeasonEpisodes, StillsTarget, Store } from './ports';
import { fail, ok, type Result } from './result';

const WRITE_BATCH = 20;

export type StillsQuery = Omit<StillsTarget, 'key' | 'episodes' | 'images'>;

export type StillsSource = {
  stills(query: StillsQuery): Promise<Result<EpisodeImage[]>>;
};

export type StillsConfig = {
  limit: number;
  concurrency: number;
  ids?: readonly number[] | undefined;
};

export type StillsReport = {
  media: number;
  updated: number;
  images: number;
  failures: string[];
};

export type StillsDeps = {
  store: Store;
  source: StillsSource;
  logger: Logger;
  config: StillsConfig;
};

export function routeStills(
  anime: StillsSource,
  others: StillsSource,
  fallback: StillsSource,
): StillsSource {
  return {
    async stills(query: StillsQuery): Promise<Result<EpisodeImage[]>> {
      const primary = query.kind === 'anime' || query.kind === 'dorama' ? anime : others;
      const found = await primary.stills(query);
      if (found.ok && found.value.length > 0) return found;
      return primary === fallback ? found : fallback.stills(query);
    },
  };
}

function pairCount(target: StillsTarget): number {
  if (target.seasons.length === 0) return new Set(target.episodes).size;
  return target.seasons.reduce((sum, season) => sum + season.episodes.length, 0);
}

type Located = EpisodeImage & { episode: number };

function seasonOf(target: StillsTarget, image: Located): number {
  const seasons = target.seasons;
  const claimed = image.season ?? null;
  if (claimed !== null) {
    const exact = seasons.find(
      (season) => season.season === claimed && season.episodes.includes(image.episode),
    );
    if (exact !== undefined) return exact.season;
  }
  const holders = seasons.filter((season) => season.episodes.includes(image.episode));
  return holders.length === 1 ? (holders[0]?.season ?? claimed ?? 0) : (claimed ?? 0);
}

function keepImage(target: StillsTarget, image: EpisodeImage): Located | null {
  if (image.episode === null || image.episode <= 0) return null;
  const found: Located = { ...image, episode: image.episode };
  if (target.seasons.length === 0) {
    return target.episodes.includes(found.episode) ? { ...found, season: 0 } : null;
  }
  const season = seasonOf(target, found);
  const holder = target.seasons.find(
    (value: SeasonEpisodes) => value.season === season && value.episodes.includes(found.episode),
  );
  if (holder !== undefined) return { ...found, season: holder.season };
  const byEpisode = target.seasons.filter((value: SeasonEpisodes) =>
    value.episodes.includes(found.episode),
  );
  if (byEpisode.length === 1) return { ...found, season: byEpisode[0]?.season ?? 0 };
  return target.episodes.includes(found.episode) ? { ...found, season: 0 } : null;
}

export async function runStills(deps: StillsDeps): Promise<Result<StillsReport>> {
  const targets = await deps.store.readStillsTargets(deps.config.limit, deps.config.ids ?? []);
  if (!targets.ok) return fail(targets.error);

  const report: StillsReport = { media: 0, updated: 0, images: 0, failures: [] };
  const pending = targets.value.filter((target) => target.images < pairCount(target));
  let next = 0;

  async function worker(): Promise<void> {
    const batch: { key: string; images: EpisodeImage[] }[] = [];

    async function flush(): Promise<void> {
      if (batch.length === 0) return;
      const written = batch.splice(0);
      const saved = await deps.store.writeEpisodeImages(written);
      if (!saved.ok) {
        report.failures.push(`write: ${saved.error}`);
        return;
      }
      report.updated += written.length;
      report.images += saved.value;
    }

    for (;;) {
      const index = next;
      next += 1;
      const target = pending[index];
      if (target === undefined) {
        await flush();
        return;
      }
      report.media += 1;
      const found = await deps.source.stills(target);
      if (!found.ok) {
        report.failures.push(`${target.key}: ${found.error}`);
        continue;
      }
      const images = found.value
        .map((image) => keepImage(target, image))
        .filter((image): image is EpisodeImage & { episode: number } => image !== null);
      if (images.length === 0) continue;
      batch.push({ key: target.key, images });
      if (batch.length >= WRITE_BATCH) await flush();
    }
  }

  await Promise.all(Array.from({ length: Math.max(1, deps.config.concurrency) }, worker));
  if (report.failures.length > 0) {
    deps.logger({
      stage: 'stills',
      source: 'kodik',
      level: 'warn',
      message: `${report.failures.length} failures`,
    });
  }
  return ok(report);
}
