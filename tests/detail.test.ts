import { describe, expect, it } from 'vitest';
import { mergeDetails } from '../src/core/detail';
import { emptyDetail } from '../src/core/domain';

const DAY = 86_400_000;

describe('mergeDetails next episode', () => {
  it('replaces a stored past date with a fresh future one', () => {
    const base = emptyDetail();
    base.nextEpisodeAt = Date.now() - 30 * DAY;
    base.nextEpisode = 4;

    const incoming = emptyDetail();
    incoming.nextEpisodeAt = Date.now() + DAY;
    incoming.nextEpisode = 9;

    const merged = mergeDetails(base, incoming);
    expect(merged.nextEpisodeAt).toBe(incoming.nextEpisodeAt);
    expect(merged.nextEpisode).toBe(9);
  });

  it('keeps a stored future date when the source has nothing newer', () => {
    const base = emptyDetail();
    base.nextEpisodeAt = Date.now() + DAY;
    base.nextEpisode = 7;

    const merged = mergeDetails(base, emptyDetail());
    expect(merged.nextEpisodeAt).toBe(base.nextEpisodeAt);
    expect(merged.nextEpisode).toBe(7);
  });

  it('does not resurrect a past date when both sides are stale', () => {
    const base = emptyDetail();
    base.nextEpisodeAt = Date.now() - 2 * DAY;
    base.nextEpisode = 2;

    const incoming = emptyDetail();
    incoming.nextEpisodeAt = Date.now() - DAY;
    incoming.nextEpisode = 3;

    const merged = mergeDetails(base, incoming);
    expect(merged.nextEpisodeAt).toBe(incoming.nextEpisodeAt);
    expect(merged.nextEpisode).toBe(3);
  });
});
