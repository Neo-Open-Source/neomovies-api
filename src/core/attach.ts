import pLimit from 'p-limit';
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
  const documents = await deps.store.readSearchDocuments();
  if (!documents.ok) return fail(documents.error);

  const limit = pLimit(deps.config.concurrency);
  const pending = documents.value.slice(0, deps.config.limit);
  await Promise.all(
    pending.map((document) =>
      limit(async () => {
        const found = await deps.store.readMedia(document.id);
        if (!found.ok || found.value === null) {
          report.failures.push(`${document.id}: ${found.ok ? 'no media' : found.error}`);
          return;
        }
        const media = found.value;
        report.media += 1;
        if (media.players.some((player) => player.provider === deps.config.provider)) return;

        const detail = await deps.enricher.enrich(candidate(media));
        if (!detail.ok) {
          report.failures.push(`${media.key}: ${detail.error}`);
          return;
        }
        const existing = new Set(media.players.map((player) => player.url));
        const players: Player[] = detail.value.players.filter(
          (player) => player.url !== '' && !existing.has(player.url),
        );
        if (players.length === 0) return;
        const saved = await deps.store.appendPlayers([{ key: media.key, players }], deps.clock());
        if (!saved.ok) {
          report.failures.push(`${media.key}: ${saved.error}`);
          return;
        }
        report.attached += 1;
        report.players += players.length;
      }),
    ),
  );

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
