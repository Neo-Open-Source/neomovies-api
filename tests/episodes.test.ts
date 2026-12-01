import { describe, expect, it } from 'vitest';
import type { Player } from '../src/core/domain';
import { newestEpisode } from '../src/core/episodes';

const NOW = 1_760_000_000_000;
const DAY = 86_400_000;

function player(episode: number, addedAt: number, provider = 'Плеер Kodik'): Player {
  return {
    provider,
    translation: 'Озвучка',
    url: `https://example.com/${provider}/${episode}/${addedAt}`,
    season: null,
    episode,
    addedAt,
  };
}

describe('newestEpisode', () => {
  it('takes the last episode that first appeared on a player', () => {
    const result = newestEpisode([
      player(1, NOW - 10 * DAY),
      player(2, NOW - 5 * DAY),
      player(3, NOW - DAY),
    ]);
    expect(result).toEqual({ addedAt: NOW - DAY, episode: 3 });
  });

  it('ignores a new dub of an already released episode', () => {
    const result = newestEpisode([
      player(1, NOW - 20 * DAY, 'Плеер Kodik'),
      player(1, NOW - DAY, 'Плеер Alloha'),
      player(2, NOW - 10 * DAY),
    ]);
    expect(result).toEqual({ addedAt: NOW - 10 * DAY, episode: 2 });
  });

  it('ignores players without a known date', () => {
    const result = newestEpisode([player(5, 0)]);
    expect(result).toEqual({ addedAt: null, episode: null });
  });

  it('uses the official episode count instead of a recent old-episode dub', () => {
    const result = newestEpisode([player(1180, NOW - 10 * DAY), player(42, NOW - DAY)], 1180);
    expect(result).toEqual({ addedAt: NOW - 10 * DAY, episode: 1180 });
  });

  it('falls back to the latest numbered episode below the official count', () => {
    const result = newestEpisode([player(1179, NOW - 5 * DAY), player(42, NOW - DAY)], 1180);
    expect(result).toEqual({ addedAt: NOW - 5 * DAY, episode: 1179 });
  });
});
