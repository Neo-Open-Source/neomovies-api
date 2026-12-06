import type { FeedCard, Site } from './domain';

export type FeedFilter = 'all' | Site;

export type BrowseQuery = {
  sort: 'popular' | 'top250' | 'fresh';
  page: number;
  limit: number;
  site: FeedFilter;
  kind?: string | undefined;
  yearFrom?: number | undefined;
  yearTo?: number | undefined;
  genres?: readonly string[] | undefined;
  format?: string | undefined;
  ageRating?: string | undefined;
  status?: string | undefined;
};

export const NON_JAPANESE_GENRES = [
  'Не японское',
  'Китайское',
  'Корейское',
  'Тайваньское',
  'Гонконгское',
] as const;

export const CARTOON_GENRES = ['Мультфильм', 'Аниме'] as const;

const NON_JAPANESE = new RegExp(NON_JAPANESE_GENRES.join('|'));

const CARTOON = new RegExp(CARTOON_GENRES.join('|'));

const FILTERS: Record<FeedFilter, (item: FeedCard) => boolean> = {
  all: () => true,
  neoani: (item) =>
    item.site === 'neoani' && !item.genres.some((genre) => NON_JAPANESE.test(genre)),
  neowatch: (item) => item.site === 'neowatch' && !item.genres.some((genre) => CARTOON.test(genre)),
};

export function filterFeed(items: readonly FeedCard[], filter: FeedFilter): FeedCard[] {
  return items.filter(FILTERS[filter]);
}
