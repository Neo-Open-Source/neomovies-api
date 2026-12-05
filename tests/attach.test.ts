import { describe, expect, it, vi } from 'vitest';
import { runAttach } from '../src/core/attach';
import { emptyDetail } from '../src/core/domain';
import { runPipeline } from '../src/core/pipeline';
import type { CandidateSource, Enricher } from '../src/core/ports';
import { ok } from '../src/core/result';
import { candidate, NOW, testDb } from './helpers/db';

const source: CandidateSource = {
  name: 'fake',
  async list(kind, page) {
    if (kind !== 'popular' || page !== 1) return ok([]);
    return ok([
      candidate(),
      candidate({
        key: 'yani_2',
        title: 'Второе аниме',
        externalIds: { ...candidate().externalIds, yani: 2 },
      }),
      candidate({
        key: 'yani_3',
        title: 'Третье аниме',
        externalIds: { ...candidate().externalIds, yani: 3 },
      }),
    ]);
  },
};

const pipelineEnricher: Enricher = {
  name: 'kodik',
  async enrich(value) {
    const detail = emptyDetail();
    detail.players = [
      {
        provider: 'Плеер Kodik',
        translation: 'Озвучка',
        url: `https://example.com/kodik/${String(value.externalIds.yani)}`,
        season: null,
        episode: 1,
        addedAt: NOW - 1_000,
      },
    ];
    return ok(detail);
  },
};

const attachEnricher: Enricher = {
  name: 'vibix',
  async enrich(value) {
    const detail = emptyDetail();
    detail.players = [
      {
        provider: 'Vibix',
        translation: 'Vibix',
        url: `https://example.com/vibix/${String(value.externalIds.yani)}`,
        season: null,
        episode: 1,
        addedAt: 0,
      },
    ];
    return ok(detail);
  },
};

describe('attach stage', () => {
  it('writes consecutive titles in one batched call', async () => {
    const db = await testDb();
    try {
      const piped = await runPipeline({
        store: db.store,
        sources: [source],
        enrichers: [pipelineEnricher],
        logger: () => undefined,
        clock: () => NOW,
        config: { pages: 1, pageSize: 10, enrichLimit: 10, concurrency: 2 },
      });
      expect(piped.ok).toBe(true);
      if (!piped.ok) return;
      expect(piped.value.visible).toBe(3);

      const append = vi.spyOn(db.store, 'appendPlayers');
      const attached = await runAttach({
        store: db.store,
        enricher: attachEnricher,
        logger: () => undefined,
        clock: () => NOW,
        config: { limit: 10, concurrency: 1, provider: 'Vibix' },
      });
      expect(attached.ok).toBe(true);
      if (!attached.ok) return;
      expect(attached.value.attached).toBe(3);
      expect(attached.value.players).toBe(3);
      expect(append).toHaveBeenCalledTimes(1);
      expect(append.mock.calls[0]?.[0]).toHaveLength(3);

      const ids = await db.store.readVisibleIds(10);
      expect(ids.ok).toBe(true);
      if (!ids.ok) return;
      const media = await db.store.readMedia(ids.value[0] ?? 0);
      expect(media.ok).toBe(true);
      if (!media.ok || media.value === null) return;
      expect(media.value.players.some((player) => player.provider === 'Vibix')).toBe(true);
    } finally {
      await db.close();
    }
  });

  it('skips titles that already have the provider', async () => {
    const db = await testDb();
    try {
      await runPipeline({
        store: db.store,
        sources: [source],
        enrichers: [pipelineEnricher],
        logger: () => undefined,
        clock: () => NOW,
        config: { pages: 1, pageSize: 10, enrichLimit: 10, concurrency: 1 },
      });
      const first = await runAttach({
        store: db.store,
        enricher: attachEnricher,
        logger: () => undefined,
        clock: () => NOW,
        config: { limit: 10, concurrency: 1, provider: 'Vibix' },
      });
      expect(first.ok && first.value.attached === 3).toBe(true);

      const second = await runAttach({
        store: db.store,
        enricher: attachEnricher,
        logger: () => undefined,
        clock: () => NOW,
        config: { limit: 10, concurrency: 1, provider: 'Vibix' },
      });
      expect(second.ok).toBe(true);
      if (second.ok) expect(second.value.attached).toBe(0);
    } finally {
      await db.close();
    }
  });
});
