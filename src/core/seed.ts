import type { Candidate, ExternalIds, ProviderItem } from './domain';
import { emptyExternalIds } from './domain';
import { canonicalKey, splitCountries } from './normalize';
import type { Logger, Store } from './ports';
import { fail, ok, type Result } from './result';

export type SeedReport = {
  examined: number;
  created: number;
  matched: number;
  players: number;
  visible: number;
};

export type SeedDeps = {
  store: Store;
  logger: Logger;
  clock: () => number;
  provider: string;
  limit: number;
  batch: number;
};

function externalIds(item: ProviderItem): ExternalIds {
  return {
    ...emptyExternalIds(),
    kp: item.kp,
    imdb: item.imdb,
    tmdb: item.tmdb,
  };
}

function toCandidate(item: ProviderItem): Candidate {
  const ids = externalIds(item);
  const kind = item.isSeries ? 'tv' : 'movie';
  return {
    key: canonicalKey(ids, item.title, item.year),
    externalIds: ids,
    kind,
    format: item.isSeries ? 'TV' : 'MOVIE',
    title: item.title,
    originalTitle: item.originalTitle,
    year: item.year,
    poster: item.poster,
    description: item.description,
    ageRating: item.ageRating,
    status: 'released',
    rating: item.rating,
    votes: null,
    releaseDate: item.releaseDate,
    genres: item.genres,
    tags: [],
    countries: splitCountries(item.country),
    signals: [],
  };
}

function pick<T>(list: readonly ProviderItem[], read: (item: ProviderItem) => T | null): T | null {
  for (const item of list) {
    const value = read(item);
    if (value !== null) return value;
  }
  return null;
}

function mergeItems(key: string, list: readonly ProviderItem[]): Candidate | null {
  const first = list[0];
  if (first === undefined) return null;

  const ids = emptyExternalIds();
  for (const item of list) {
    if (ids.kp === null) ids.kp = item.kp;
    if (ids.imdb === null) ids.imdb = item.imdb;
    if (ids.tmdb === null) ids.tmdb = item.tmdb;
  }

  return {
    ...toCandidate(first),
    key,
    externalIds: ids,
    originalTitle: pick(list, (item) => item.originalTitle),
    poster: pick(list, (item) => item.poster),
    description: pick(list, (item) => item.description),
    rating: pick(list, (item) => item.rating),
    releaseDate: pick(list, (item) => item.releaseDate),
    ageRating: pick(list, (item) => item.ageRating),
    genres: pick(list, (item) => (item.genres.length === 0 ? null : item.genres)) ?? [],
  };
}

export async function runSeed(deps: SeedDeps): Promise<Result<SeedReport>> {
  const report: SeedReport = { examined: 0, created: 0, matched: 0, players: 0, visible: 0 };
  const migrated = await deps.store.migrate();
  if (!migrated.ok) return fail(migrated.error);

  const pool = await deps.store.readPublicIds();
  if (!pool.ok) return fail(pool.error);
  const taken = pool.value;

  while (report.examined < deps.limit) {
    const remaining = Math.min(deps.batch, deps.limit - report.examined);
    const targets = await deps.store.readProviderTargets(deps.provider, remaining, deps.clock());
    if (!targets.ok) return fail(targets.error);
    if (targets.value.length === 0) break;

    const items = targets.value;
    const [tmdb, imdb, kp] = await Promise.all([
      deps.store.readMediaKeysByExternal(
        'tmdb',
        items.flatMap((item) => (item.tmdb === null ? [] : [String(item.tmdb)])),
      ),
      deps.store.readMediaKeysByExternal(
        'imdb',
        items.flatMap((item) => (item.imdb === null ? [] : [item.imdb])),
      ),
      deps.store.readMediaKeysByExternal(
        'kp',
        items.flatMap((item) => (item.kp === null ? [] : [String(item.kp)])),
      ),
    ]);
    if (!tmdb.ok) return fail(tmdb.error);
    if (!imdb.ok) return fail(imdb.error);
    if (!kp.ok) return fail(kp.error);

    const lookups = { tmdb: tmdb.value, imdb: imdb.value, kp: kp.value };
    const groups = new Map<string, ProviderItem[]>();
    const matched = new Set<string>();
    for (const item of items) {
      const known = matchKey(item, lookups);
      const key = known ?? toCandidate(item).key;
      if (known !== null) matched.add(key);
      const list = groups.get(key) ?? [];
      list.push(item);
      groups.set(key, list);
    }

    const fresh: Candidate[] = [];
    for (const [key, list] of groups) {
      if (matched.has(key)) continue;
      const candidate = mergeItems(key, list);
      if (candidate !== null) fresh.push(candidate);
    }

    const created = new Map<string, number>();
    if (fresh.length > 0) {
      const written = await deps.store.seedCandidates(fresh, taken);
      if (!written.ok) return fail(written.error);
      for (const [key, id] of written.value) created.set(key, id);
      report.created += written.value.size;
    }

    const players = [...groups].map(([key, list]) => ({
      key,
      players: list.flatMap((item) => item.players),
    }));

    const appended = await deps.store.appendPlayers(players, deps.clock(), created);
    if (!appended.ok) return fail(appended.error);
    report.players += appended.value;
    report.matched += groups.size;

    const keys = [...groups.keys()];
    const visible = await deps.store.markVisible(keys);
    if (!visible.ok) return fail(visible.error);
    report.visible += visible.value;

    const at = deps.clock();
    const marked = await deps.store.markProviderMatched(
      deps.provider,
      items.map((item) => item.providerId),
      at,
    );
    if (!marked.ok) return fail(marked.error);

    report.examined += items.length;
    deps.logger({
      stage: 'seed',
      source: deps.provider,
      level: 'info',
      message: `examined ${report.examined}, created ${report.created}, matched ${report.matched}, players ${report.players}`,
    });
  }
  return ok(report);
}

function matchKey(
  item: ProviderItem,
  lookups: {
    tmdb: Map<string, string>;
    imdb: Map<string, string>;
    kp: Map<string, string>;
  },
): string | null {
  if (item.tmdb !== null) {
    const key = lookups.tmdb.get(String(item.tmdb));
    if (key !== undefined) return key;
  }
  if (item.imdb !== null) {
    const key = lookups.imdb.get(item.imdb);
    if (key !== undefined) return key;
  }
  if (item.kp !== null) {
    const key = lookups.kp.get(String(item.kp));
    if (key !== undefined) return key;
  }
  return null;
}
