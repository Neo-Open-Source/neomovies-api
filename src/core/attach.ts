import type { Candidate, Media, Player } from './domain';
import type { Enricher, Logger, Store } from './ports';
import { fail, ok, type Result } from './result';

export type AttachConfig = {
  limit: number;
  concurrency: number;
  provider: string;
};

export type AttachReport = {
  media: number;
  attached: number;
  players: number;
  failures: string[];
};

export type AttachDeps = {
  store: Store;
  enricher: Enricher;
  logger: Logger;
  clock: () => number;
  config: AttachConfig;
};

const WRITE_BATCH = 20;

type Pending = { key: string; players: Player[] };

function candidate(media: Media): Candidate {
  return {
    key: media.key,
    externalIds: media.externalIds,
    kind: media.kind,
    format: media.format,
    title: media.title,
    originalTitle: media.originalTitle,
    year: media.year,
    poster: media.poster,
    description: media.description,
    ageRating: media.ageRating,
    status: media.status,
    rating: media.rating,
    votes: media.votes,
    releaseDate: media.releaseDate,
    genres: media.genres,
    tags: media.tags,
    countries: media.countries,
    signals: [],
  };
}

export async function runAttach(deps: AttachDeps): Promise<Result<AttachReport>> {
  const report: AttachReport = { media: 0, attached: 0, players: 0, failures: [] };
  const documents = await deps.store.readVisibleIds(deps.config.limit);
  if (!documents.ok) return fail(documents.error);

  const ids = documents.value;
  let next = 0;

  async function flush(batch: Pending[]): Promise<void> {
    if (batch.length === 0) return;
    const saved = await deps.store.appendPlayers(batch, deps.clock());
    if (!saved.ok) {
      report.failures.push(`append: ${saved.error}`);
      return;
    }
    report.attached += batch.length;
    report.players += saved.value;
  }

  async function worker(): Promise<void> {
    const batch: Pending[] = [];
    for (;;) {
      const index = next;
      next += 1;
      const id = ids[index];
      if (id === undefined) break;
      report.media += 1;
      const found = await deps.store.readMedia(id);
      if (!found.ok || found.value === null) {
        report.failures.push(`${id}: ${found.ok ? 'no media' : found.error}`);
        continue;
      }
      const media = found.value;
      if (media.players.some((player) => player.provider === deps.config.provider)) continue;

      const detail = await deps.enricher.enrich(candidate(media));
      if (!detail.ok) {
        report.failures.push(`${media.key}: ${detail.error}`);
        continue;
      }
      const existing = new Set(media.players.map((player) => player.url));
      const players = detail.value.players.filter(
        (player) => player.url !== '' && !existing.has(player.url),
      );
      if (players.length === 0) continue;
      batch.push({ key: media.key, players });
      if (batch.length >= WRITE_BATCH) await flush(batch.splice(0));
    }
    await flush(batch);
  }

  await Promise.all(Array.from({ length: Math.max(1, deps.config.concurrency) }, worker));

  if (report.failures.length > 0) {
    deps.logger({
      stage: 'attach',
      source: deps.config.provider,
      level: 'warn',
      message: `${report.failures.length} failures`,
    });
  }
  return ok(report);
}
