import { describe, expect, test } from 'vitest';
import {
  canonicalTranslation,
  hiddenPlayerUi,
  needsProviderSeasons,
  orderPlayers,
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

describe('player ordering', () => {
  const player = (translation: string, url: string) => ({
    provider: 'Alloha',
    translation,
    url,
    season: null,
    episode: null,
    addedAt: 0,
  });

  test('drops duplicate URLs and puts dubbing first', () => {
    const players = [
      player('Живов', 'https://aport-as.allarknow.online/?translation=68'),
      player('Оригинальный', 'https://aport-as.allarknow.online/?translation=93'),
      player('Дубляж', 'https://aport-as.allarknow.online/?translation=66'),
      player('Дублированный', 'https://aport-as.allarknow.online/?translation=66'),
      player('Профессиональный многоголосый', 'https://aport-as.allarknow.online/?translation=87'),
      player('Субтитры', 'https://aport-as.allarknow.online/?translation=79'),
    ];
    const ordered = orderPlayers(players);
    expect(ordered.map((entry) => entry.translation)).toEqual([
      'Дубляж',
      'Профессиональный многоголосый',
      'Живов',
      'Субтитры',
      'Оригинальный',
    ]);
  });

  test('ranks dubbed studio tracks above the rest', () => {
    const ordered = orderPlayers([
      player('AniLibria', 'https://example.com/1'),
      player('Дубляж HDrezka St.', 'https://example.com/2'),
      player('Украинский', 'https://example.com/3'),
    ]);
    expect(ordered.map((entry) => entry.translation)).toEqual([
      'Дубляж HDrezka St.',
      'AniLibria',
      'Украинский',
    ]);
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
