import { describe, expect, test } from 'vitest';
import { canonicalTranslation } from '../src/core/players';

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
