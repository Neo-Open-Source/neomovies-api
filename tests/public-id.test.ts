import { describe, expect, it } from 'vitest';
import { publicId } from '../src/core/public-id';

describe('publicId', () => {
  it('never returns fewer than three digits', () => {
    const taken = new Set<number>();
    for (let index = 0; index < 100; index += 1) {
      const id = publicId(taken);
      expect(id).toBeGreaterThanOrEqual(100);
    }
  });

  it('keeps ids unique', () => {
    const taken = new Set<number>();
    const ids = Array.from({ length: 200 }, () => publicId(taken));
    expect(new Set(ids).size).toBe(ids.length);
  });
});
