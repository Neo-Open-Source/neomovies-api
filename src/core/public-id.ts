const RANGES: readonly (readonly [number, number])[] = [
  [100_000, 999_999],
  [1_000_000, 9_999_999],
  [10_000, 99_999],
  [1_000, 9_999],
  [100, 999],
  [10_000_000, 99_999_999],
];

function randomBetween(min: number, max: number): number {
  const value = crypto.getRandomValues(new Uint32Array(1))[0] ?? 0;
  return min + (value % (max - min + 1));
}

export function publicId(taken: Set<number>): number {
  for (const [min, max] of RANGES) {
    for (let attempt = 0; attempt < 32; attempt += 1) {
      const id = randomBetween(min, max);
      if (taken.has(id)) continue;
      taken.add(id);
      return id;
    }
  }
  let id = 100;
  while (taken.has(id)) id += 1;
  taken.add(id);
  return id;
}
