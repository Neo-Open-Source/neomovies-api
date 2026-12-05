import { afterEach, describe, expect, it, vi } from 'vitest';
import { createAllohaSeasons, parseSeasonFiles } from '../src/adapters/alloha/seasons';
import { emptyDetail } from '../src/core/domain';
import type { SeasonTarget, Store } from '../src/core/ports';
import { fail, ok } from '../src/core/result';
import { barePlayerUrl, runSeasons, seasonPlayers } from '../src/core/seasons';
import { candidate, testDb } from './helpers/db';

afterEach(() => vi.unstubAllGlobals());

const playerUrl =
  'https://aport-as.allarknow.online/?token_movie=a1&token=b2&season=1&episode=1&translation=13&hidden=season%2Cepisode%2Ctranslation';

const fileList = {
  type: 'serial',
  all: {
    '1': {
      '1': { t13: { translation: 'Coldfilm', id_translation: 13 } },
      '2': { t13: { translation: 'Coldfilm', id_translation: 13 } },
    },
    '2': {
      '1': { t85: { translation: 'HDrezka', id_translation: 85 } },
    },
  },
};

const page = `<script>const fileList = JSON.parse('${JSON.stringify(fileList)}');</script>`;

const target: SeasonTarget = {
  id: 7,
  key: 'alloha_7',
  url: playerUrl,
  seasons: 1,
  episodes: 2,
  addedAt: 1_700_000_000_000,
};

function stubStore(overrides: Partial<Store>): Store {
  return {
    readSeasonTargets: async () => ok([target]),
    replaceSeasonPlayers: async () => ok(0),
    ...overrides,
  } as unknown as Store;
}

describe('alloha seasons', () => {
  it('reads every season and episode from the player payload', () => {
    expect(parseSeasonFiles(page)).toEqual([
      { season: 1, episode: 1, translation: 'Coldfilm', translationId: 13 },
      { season: 1, episode: 2, translation: 'Coldfilm', translationId: 13 },
      { season: 2, episode: 1, translation: 'HDrezka', translationId: 85 },
    ]);
  });

  it('ignores pages without a serial payload', () => {
    expect(parseSeasonFiles('<html></html>')).toEqual([]);
    expect(parseSeasonFiles(`const fileList = JSON.parse('{"type":"movie"}');`)).toEqual([]);
  });

  it('builds player urls per season, episode and translation', () => {
    const players = seasonPlayers(target, parseSeasonFiles(page));
    expect(players).toHaveLength(3);
    expect(players[0]).toMatchObject({
      provider: 'Alloha',
      translation: 'Coldfilm',
      season: 1,
      episode: 1,
      addedAt: target.addedAt,
    });
    const url = new URL(players[0]?.url ?? '');
    expect(url.searchParams.get('season')).toBe('1');
    expect(url.searchParams.get('episode')).toBe('1');
    expect(url.searchParams.get('translation')).toBe('13');
    expect(url.searchParams.get('hidden')).toBe('season,episode,translation');
  });

  it('strips the per-episode parameters from the base url', () => {
    expect(barePlayerUrl(playerUrl)).toBe(
      'https://aport-as.allarknow.online/?token_movie=a1&token=b2',
    );
  });
});

describe('runSeasons', () => {
  it('replaces the players when the provider knows more seasons', async () => {
    const source = createAllohaSeasons({ referer: 'https://example.com/' });
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response(page, { status: 200 })),
    );
    const writes: { id: number; count: number }[] = [];
    const result = await runSeasons({
      store: stubStore({
        replaceSeasonPlayers: async (id, players) => {
          writes.push({ id, count: players.length });
          return ok(players.length);
        },
      }),
      source,
      logger: () => {},
      config: { limit: 10, concurrency: 1 },
    });
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(writes).toEqual([{ id: 7, count: 3 }]);
    expect(result.value).toMatchObject({ fetched: 1, replaced: 1, players: 3 });
  });

  it('skips a title the provider does not extend', async () => {
    const source = createAllohaSeasons({ referer: 'https://example.com/' });
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response(page, { status: 200 })),
    );
    const writes: unknown[] = [];
    const result = await runSeasons({
      store: stubStore({
        readSeasonTargets: async () => ok([{ ...target, seasons: 2, episodes: 3 }]),
        replaceSeasonPlayers: async (id, players) => {
          writes.push({ id, players });
          return ok(players.length);
        },
      }),
      source,
      logger: () => {},
      config: { limit: 10, concurrency: 1 },
    });
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(writes).toEqual([]);
    expect(result.value).toMatchObject({ fetched: 1, replaced: 0, skipped: 1 });
  });

  it('collects source failures instead of aborting the run', async () => {
    const result = await runSeasons({
      store: stubStore({}),
      source: { files: async () => fail('HTTP 404') },
      logger: () => {},
      config: { limit: 10, concurrency: 2 },
    });
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.value.replaced).toBe(0);
    expect(result.value.failures).toEqual(['alloha_7: HTTP 404']);
  });
});

describe('season targets', () => {
  it('selects visible titles whose players cover fewer seasons than tmdb knows', async () => {
    const db = await testDb();
    await db.store.migrate();
    try {
      await db.store.upsertCandidates([
        candidate({ key: 'alloha_1', kind: 'tv', title: 'Сериал' }),
      ]);
      const detail = emptyDetail();
      detail.totalSeasons = 2;
      detail.totalEpisodes = 3;
      detail.players = [
        {
          provider: 'Alloha',
          translation: 'Coldfilm',
          url: playerUrl,
          season: 1,
          episode: 1,
          addedAt: 1_700_000_000_000,
        },
      ];
      await db.store.upsertDetails([{ key: 'alloha_1', detail, visible: true }]);

      const before = await db.store.readSeasonTargets(10);
      expect(before.ok).toBe(true);
      if (!before.ok) return;
      expect(before.value).toHaveLength(1);
      expect(before.value[0]).toMatchObject({ key: 'alloha_1', seasons: 1, episodes: 1 });

      const playable = await db.store.readPlayableIds(10);
      expect(playable.ok).toBe(true);
      if (!playable.ok) return;
      expect(playable.value).toEqual([before.value[0]?.id]);

      const players = seasonPlayers(target, parseSeasonFiles(page));
      const saved = await db.store.replaceSeasonPlayers(before.value[0]?.id ?? 0, players);
      expect(saved.ok).toBe(true);

      const media = await db.sql.execute({
        sql: 'SELECT last_season, last_episode, first_episode FROM media WHERE key=?',
        args: ['alloha_1'],
      });
      expect(Number(media.rows[0]?.last_season)).toBe(2);
      expect(Number(media.rows[0]?.last_episode)).toBe(2);
      expect(Number(media.rows[0]?.first_episode)).toBe(1);

      const after = await db.store.readSeasonTargets(10);
      expect(after.ok).toBe(true);
      if (!after.ok) return;
      expect(after.value).toHaveLength(0);
    } finally {
      await db.close();
    }
  });

  it('skips titles without a known season total', async () => {
    const db = await testDb();
    await db.store.migrate();
    try {
      await db.store.upsertCandidates([candidate({ key: 'alloha_2', kind: 'tv' })]);
      const detail = emptyDetail();
      detail.players = [
        {
          provider: 'Alloha',
          translation: 'Coldfilm',
          url: playerUrl,
          season: 1,
          episode: 1,
          addedAt: 1_700_000_000_000,
        },
      ];
      await db.store.upsertDetails([{ key: 'alloha_2', detail, visible: true }]);

      const targets = await db.store.readSeasonTargets(10);
      expect(targets.ok).toBe(true);
      if (!targets.ok) return;
      expect(targets.value).toHaveLength(0);
    } finally {
      await db.close();
    }
  });
});
