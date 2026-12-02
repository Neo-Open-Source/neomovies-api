import type { EpisodeImage } from './domain';
import type { Logger, StillsTarget, Store } from './ports';
import { fail, ok, type Result } from './result';

export type StillsQuery = Omit<StillsTarget, 'key' | 'episodes' | 'images'>;

export type StillsSource = {
  stills(query: StillsQuery): Promise<Result<EpisodeImage[]>>;
};

export type StillsConfig = {
  limit: number;
  concurrency: number;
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

export async function runStills(deps: StillsDeps): Promise<Result<StillsReport>> {
  const targets = await deps.store.readStillsTargets(deps.config.limit);
  if (!targets.ok) return fail(targets.error);

  const report: StillsReport = { media: 0, updated: 0, images: 0, failures: [] };
  const pending = targets.value.filter((target) => target.images < new Set(target.episodes).size);
  let next = 0;

  async function worker(): Promise<void> {
    for (;;) {
      const index = next;
      next += 1;
      const target = pending[index];
      if (target === undefined) return;
      report.media += 1;
      const found = await deps.source.stills(target);
      if (!found.ok) {
        report.failures.push(`${target.key}: ${found.error}`);
        continue;
      }
      const images = found.value.filter(
        (image): image is EpisodeImage & { episode: number } =>
          image.episode !== null && target.episodes.includes(image.episode),
      );
      if (images.length === 0) continue;
      const saved = await deps.store.writeEpisodeImages([{ key: target.key, images }]);
      if (!saved.ok) {
        report.failures.push(`${target.key}: ${saved.error}`);
        continue;
      }
      report.updated += 1;
      report.images += saved.value;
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
