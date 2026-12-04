import pLimit from 'p-limit';
import type { PosterTarget } from './domain';
import type { Logger, Store } from './ports';
import { fail, ok, type Result } from './result';

export type KpPosterSource = {
  poster(kp: number): Promise<Result<string | null>>;
};

export type TmdbPosterSource = {
  poster(tmdb: number, isSeries: boolean): Promise<Result<string | null>>;
};

export type PostersDeps = {
  store: Store;
  kp: KpPosterSource;
  tmdb: TmdbPosterSource;
  logger: Logger;
  limit: number;
  batch: number;
  concurrency: number;
};

export type PostersReport = {
  examined: number;
  found: number;
  updated: number;
};

async function resolve(
  deps: Pick<PostersDeps, 'kp' | 'tmdb'>,
  target: PosterTarget,
): Promise<Result<string | null>> {
  if (target.kp !== null) {
    const found = await deps.kp.poster(target.kp);
    if (!found.ok) return found;
    if (found.value !== null) return found;
  }
  if (target.tmdb === null) return ok(null);
  return deps.tmdb.poster(target.tmdb, target.isSeries);
}

export async function runPosters(deps: PostersDeps): Promise<Result<PostersReport>> {
  const report: PostersReport = { examined: 0, found: 0, updated: 0 };
  const limit = pLimit(deps.concurrency);

  while (report.examined < deps.limit) {
    const remaining = Math.min(deps.batch, deps.limit - report.examined);
    const targets = await deps.store.readPosterTargets(remaining);
    if (!targets.ok) return fail(targets.error);
    if (targets.value.length === 0) break;

    const resolved = await Promise.all(
      targets.value.map((target) =>
        limit(async () => ({ target, poster: await resolve(deps, target) })),
      ),
    );

    const items = resolved.map((item) => {
      const poster = item.poster.ok ? item.poster.value : null;
      if (poster !== null) report.found += 1;
      return { target: item.target, poster, checked: item.poster.ok };
    });

    const written = await deps.store.writePosters(items);
    if (!written.ok) return fail(written.error);
    report.updated += written.value;

    report.examined += targets.value.length;
    deps.logger({
      stage: 'posters',
      source: 'kp',
      level: 'info',
      message: `examined ${report.examined}, found ${report.found}, updated ${report.updated}`,
    });
  }

  return ok(report);
}
