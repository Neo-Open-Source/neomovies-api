import { describe, expect, test } from 'vitest';
import {
  canonicalTranslation,
  hiddenPlayerUi,
  needsProviderSeasons,
  playerCoverage,
  revealedPlayerUi,
} from '../src/core/players';

describe('canonicalTranslation', () => {
  test('merges dubbing variants into Дубляж', () => {
    for (const raw of [
      'Дубляж',
      'Дублированный',
      'Озвучка Дублированная',
      'Профессиональный (дублированный)',
      'Профессиональный (дубляж)',
      'Профессиональный дубляж',
      'Продубляж',
      'Русский Дубляж',
    ]) {
      expect(canonicalTranslation(raw)).toBe('Дубляж');
    }
  });

  test('strips Озвучка and Дубляж prefixes before studio names', () => {
    expect(canonicalTranslation('Озвучка AniLibria')).toBe('AniLibria');
    expect(canonicalTranslation('Дубляж AniLibria')).toBe('AniLibria');
    expect(canonicalTranslation('Озвучка Дубляж AniStar')).toBe('AniStar');
    expect(canonicalTranslation('Озвучка ТО Дубляжная')).toBe('ТО Дубляжная');
    expect(canonicalTranslation('Дубляж ТО Дубляжная')).toBe('ТО Дубляжная');
    expect(canonicalTranslation('Озвучка StudioBand')).toBe('Студийная Банда');
    expect(canonicalTranslation('Дубляж RedHeadSound')).toBe('Red Head Sound');
  });

  test('preserves standalone Озвучка and Дубляж', () => {
    expect(canonicalTranslation('Озвучка')).toBe('Озвучка');
    expect(canonicalTranslation('Дубляж')).toBe('Дубляж');
  });
});

describe('player coverage', () => {
  const player = (season: number | null, episode: number | null) => ({ season, episode });

  test('counts distinct seasons and season/episode pairs', () => {
    const players = [
      player(null, null),
      player(1, 1),
      player(1, 2),
      player(2, 1),
      player(2, 1),
      player(3, 10),
    ];
    expect(playerCoverage(players)).toEqual({ seasons: 3, episodes: 4 });
  });

  test('asks for the provider selectors only when TMDB knows more', () => {
    const players = [player(1, 1), player(1, 2), player(2, 1)];
    expect(needsProviderSeasons(players, 2, 3)).toBe(false);
    expect(needsProviderSeasons(players, 29, 337)).toBe(true);
    expect(needsProviderSeasons(players, 2, 9)).toBe(true);
    expect(needsProviderSeasons(players, null, null)).toBe(false);
  });

  test('revealedPlayerUi drops the hidden list only for Alloha hosts', () => {
    const hidden =
      'https://aport-as.allarknow.online/?token_movie=1&season=1&episode=1&hidden=season%2Cepisode%2Ctranslation';
    const parsed = new URL(revealedPlayerUi(hidden));
    expect(parsed.searchParams.has('hidden')).toBe(false);
    expect(parsed.searchParams.get('season')).toBe('1');

    const kodik = hiddenPlayerUi('https://kodik.info/serial/1/abc/720p');
    expect(new URL(revealedPlayerUi(kodik)).searchParams.get('only_season')).toBe('true');
  });
});
