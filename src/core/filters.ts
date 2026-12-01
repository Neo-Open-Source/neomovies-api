import type { FeedCard, Site } from './domain';

export type FeedFilter = 'all' | Site;

const NON_JAPANESE = /Не японское|Китайское|Корейское|Тайваньское|Гонконгское/;

const FILTERS: Record<FeedFilter, (item: FeedCard) => boolean> = {
  all: () => true,
  neoani: (item) =>
    item.site === 'neoani' && !item.genres.some((genre) => NON_JAPANESE.test(genre)),
  neowatch: (item) => item.site === 'neowatch',
};

export function filterFeed(items: readonly FeedCard[], filter: FeedFilter): FeedCard[] {
  return items.filter(FILTERS[filter]);
}
