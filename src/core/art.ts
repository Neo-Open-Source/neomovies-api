import type { ArtDetail, ArtPatch, ArtSource, ArtTarget, Logger, Store } from './ports';
import { fail, ok, type Result } from './result';

export type ArtConfig = {
  limit: number;
  concurrency: number;
  ids?: readonly number[] | undefined;
};

export type ArtReport = {
  titles: number;
  fetched: number;
  described: number;
  bannered: number;
  meta: number;
  failures: string[];
};

export type ArtDeps = {
  store: Store;
  source: ArtSource;
  logger: Logger;
  config: ArtConfig;
};

function clean(value: string | null): string | null {
  const text = value?.trim() ?? '';
  return text === '' ? null : text;
}

// The player catalog often carries the full synopsis while TMDB has one line,
// so the provider text wins whenever it says more. TMDB fills the gaps.
export function bestDescription(target: ArtTarget, overview: string | null): string | null {
  const current = clean(target.description);
  const provider = clean(target.providerDescription);
  if (provider !== null && (current === null || provider.length > current.length)) return provider;
  return current ?? clean(overview);
}

export function needsRemote(target: ArtTarget): boolean {
  const description = clean(target.description) ?? clean(target.providerDescription);
  return (
    clean(target.banner) === null ||
    description === null ||
    target.genres === 0 ||
    target.rating === null ||
    target.year === null ||
    target.runtime === null
  );
}

export async function runArt(deps: ArtDeps): Promise<Result<ArtReport>> {
  const targets = await deps.store.readArtTargets(deps.config.limit, deps.config.ids ?? []);
  if (!targets.ok) return fail(targets.error);
  const list = targets.value;

  const report: ArtReport = {
    titles: 0,
    fetched: 0,
    described: 0,
    bannered: 0,
    meta: 0,
    failures: [],
  };
  const patches: ArtPatch[] = [];
  let next = 0;

  async function worker(): Promise<void> {
    for (;;) {
      const index = next;
      next += 1;
      const target = list[index];
      if (target === undefined) return;
      report.titles += 1;

      let detail: ArtDetail | null = null;
      if (needsRemote(target)) {
        const found = await deps.source.detail(target.kind === 'tv' ? 'tv' : 'movie', target.tmdb);
        if (!found.ok) {
          report.failures.push(`${String(target.id)}: ${found.error}`);
          continue;
        }
        report.fetched += 1;
        detail = found.value;
      }
      const overview = detail?.overview ?? null;
      const backdrop = detail?.backdrop ?? null;

      const description = bestDescription(target, overview);
      const banner = clean(target.banner) ?? clean(backdrop);
      const patch: ArtPatch = {
        id: target.id,
        description: null,
        banner: null,
        genres:
          target.genres === 0 && (detail?.genres.length ?? 0) > 0 ? (detail?.genres ?? null) : null,
        rating: target.rating === null ? (detail?.rating ?? null) : null,
        votes: target.votes === null ? (detail?.votes ?? null) : null,
        year: target.year === null ? (detail?.year ?? null) : null,
        runtime: target.runtime === null ? (detail?.runtime ?? null) : null,
      };
      if (description !== null && description !== clean(target.description)) {
        patch.description = description;
        report.described += 1;
      }
      if (banner !== null && banner !== clean(target.banner)) {
        patch.banner = banner;
        report.bannered += 1;
      }
      if (
        patch.genres !== null ||
        patch.rating !== null ||
        patch.votes !== null ||
        patch.year !== null ||
        patch.runtime !== null
      ) {
        report.meta += 1;
      }
      if (
        patch.description !== null ||
        patch.banner !== null ||
        patch.genres !== null ||
        patch.rating !== null ||
        patch.votes !== null ||
        patch.year !== null ||
        patch.runtime !== null
      ) {
        patches.push(patch);
      }
    }
  }

  await Promise.all(Array.from({ length: Math.max(1, deps.config.concurrency) }, () => worker()));

  if (patches.length > 0) {
    const written = await deps.store.writeArt(patches);
    if (!written.ok) return fail(written.error);
  }
  deps.logger({
    stage: 'art',
    source: 'tmdb',
    level: report.failures.length > 0 ? 'warn' : 'info',
    message: `titles ${report.titles}, described ${report.described}, bannered ${report.bannered}, meta ${report.meta}`,
  });
  return ok(report);
}
