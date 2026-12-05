import type { ExternalIds, Rating } from '../../core/domain';
import { emptyExternalIds } from '../../core/domain';

export function parseJson<T>(raw: string | null | undefined, fallback: T): T {
  if (raw === null || raw === undefined || raw === '') return fallback;
  try {
    return JSON.parse(raw) as T;
  } catch {
    return fallback;
  }
}

export function externalIds(raw: string | null | undefined): ExternalIds {
  const parsed = parseJson<Partial<ExternalIds>>(raw, {});
  return { ...emptyExternalIds(), ...parsed };
}

export function ratings(raw: string | null | undefined): Rating[] {
  const parsed = parseJson<unknown>(raw, []);
  if (!Array.isArray(parsed)) return [];
  return parsed.filter(
    (item): item is Rating =>
      typeof item === 'object' &&
      item !== null &&
      typeof (item as Rating).source === 'string' &&
      typeof (item as Rating).value === 'number',
  );
}

export function genreList(raw: string | null | undefined): string[] {
  const parsed = parseJson<unknown>(raw, []);
  if (!Array.isArray(parsed)) return [];
  return parsed.filter((item): item is string => typeof item === 'string');
}
