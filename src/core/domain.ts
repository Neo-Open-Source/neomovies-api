export const FEEDS = ['popular', 'top250', 'fresh'] as const;
export type Feed = (typeof FEEDS)[number];

export const MEDIA_KINDS = ['anime', 'movie', 'tv', 'dorama'] as const;
export type MediaKind = (typeof MEDIA_KINDS)[number];

export const SITES = ['neoani', 'neowatch'] as const;
export type Site = (typeof SITES)[number];

export const LIBRARIES = ['neowatch', 'neoani', 'neodrama'] as const;
export type Library = (typeof LIBRARIES)[number];

const EASTERN_COUNTRIES = new Set([
  'Корея Южная',
  'Корея Северная',
  'Китай',
  'Тайвань',
  'Гонконг',
  'Япония',
  'Таиланд',
  'Турция',
  'Индия',
  'Индонезия',
  'Вьетнам',
]);

export function libraryFor(kind: MediaKind, countries: readonly string[] = []): Library {
  if (kind === 'anime') return 'neoani';
  if (kind === 'dorama') return 'neodrama';
  if (kind === 'tv' && countries.some((country) => EASTERN_COUNTRIES.has(country))) {
    return 'neodrama';
  }
  return 'neowatch';
}

export function siteForKind(kind: MediaKind): Site {
  return kind === 'anime' || kind === 'dorama' ? 'neoani' : 'neowatch';
}

export function siteForLibrary(library: Library): Site {
  return library === 'neoani' ? 'neoani' : 'neowatch';
}

export const MEDIA_STATUSES = ['ongoing', 'released', 'anons'] as const;
export type MediaStatus = (typeof MEDIA_STATUSES)[number];

export const MEDIA_FORMATS = [
  'TV',
  'MOVIE',
  'ONA',
  'OVA',
  'SPECIAL',
  'SHORT_TV',
  'SHORT_MOVIE',
] as const;
export type MediaFormat = (typeof MEDIA_FORMATS)[number];

export type ExternalIds = {
  yani: number | null;
  shikimori: number | null;
  mal: number | null;
  kp: number | null;
  imdb: string | null;
  tmdb: number | null;
};

export function emptyExternalIds(): ExternalIds {
  return { yani: null, shikimori: null, mal: null, kp: null, imdb: null, tmdb: null };
}

export function mergeExternalIds(target: ExternalIds, source: ExternalIds): void {
  if (target.yani === null) target.yani = source.yani;
  if (target.shikimori === null) target.shikimori = source.shikimori;
  if (target.mal === null) target.mal = source.mal;
  if (target.kp === null) target.kp = source.kp;
  if (target.imdb === null) target.imdb = source.imdb;
  if (target.tmdb === null) target.tmdb = source.tmdb;
}

export type Rating = { source: string; value: number; votes: number };

export type PosterTarget = {
  providerId: string;
  kp: number | null;
  tmdb: number | null;
  isSeries: boolean;
};

export type ProviderItem = {
  providerId: string;
  kp: number | null;
  imdb: string | null;
  tmdb: number | null;
  title: string;
  originalTitle: string | null;
  year: number | null;
  country: string;
  isSeries: boolean;
  poster: string | null;
  description: string | null;
  genres: string[];
  rating: number | null;
  ageRating: string | null;
  runtime: number | null;
  releaseDate: string | null;
  players: Player[];
  addedAt: number;
};

export type Player = {
  provider: string;
  translation: string;
  url: string;
  season: number | null;
  episode: number | null;
  addedAt: number;
};

export type SeasonStat = {
  season: number;
  episodes: number;
  firstEpisode: number;
};

export type Character = {
  id: number;
  name: string;
  russian: string | null;
  image: string;
  imageOriginal?: string | null;
  role: 'main' | 'support';
  seiyuu: string | null;
  vaImage: string | null;
  vaImageOriginal?: string | null;
};

export type FranchiseEntry = {
  title: string;
  year: number | null;
  poster: string | null;
  externalIds: ExternalIds;
  position: number;
  relation: string | null;
  posterOriginal?: string | null;
};

export type EpisodeImage = {
  episode: number | null;
  season?: number | null;
  url: string;
  original: string;
};

export type Franchise = { key: string; title: string; entries: FranchiseEntry[] };

export type MediaDetail = {
  externalIds: ExternalIds;
  ratings: Rating[];
  players: Player[];
  characters: Character[];
  aliases: string[];
  franchise: Franchise | null;
  runtime: number | null;
  banner: string | null;
  status: MediaStatus | null;
  totalSeasons: number | null;
  totalEpisodes: number | null;
  nextEpisodeAt: number | null;
  nextEpisode: number | null;
  nextEpisodeFinale: boolean;
  airedEpisodes: number | null;
  episodeImages: EpisodeImage[];
  countries: string[];
  titleEn: string | null;
  titleUk: string | null;
};

export function emptyDetail(): MediaDetail {
  return {
    externalIds: emptyExternalIds(),
    ratings: [],
    players: [],
    characters: [],
    aliases: [],
    franchise: null,
    runtime: null,
    banner: null,
    status: null,
    totalSeasons: null,
    totalEpisodes: null,
    nextEpisodeAt: null,
    nextEpisode: null,
    nextEpisodeFinale: false,
    airedEpisodes: null,
    episodeImages: [],
    countries: [],
    titleEn: null,
    titleUk: null,
  };
}

export type ScheduleItem = {
  id: number;
  kind: MediaKind;
  format: MediaFormat | null;
  title: string;
  poster: string | null;
  at: number;
  episode: number | null;
  finale: boolean;
  posterOriginal?: string | null;
  site: Site;
};

export type Media = {
  id: number;
  key: string;
  kind: MediaKind;
  format: MediaFormat | null;
  title: string;
  originalTitle: string | null;
  year: number | null;
  poster: string | null;
  posterOriginal?: string | null;
  banner: string | null;
  bannerOriginal?: string | null;
  description: string | null;
  ageRating: string | null;
  status: MediaStatus;
  genres: string[];
  tags: string[];
  countries: string[];
  rating: number | null;
  votes: number | null;
  releaseDate: string | null;
  runtime: number | null;
  nextEpisodeAt: number | null;
  nextEpisode: number | null;
  totalSeasons: number | null;
  totalEpisodes: number | null;
  titleEn: string | null;
  titleUk: string | null;
  externalIds: ExternalIds;
  ratings: Rating[];
  seasonStats: SeasonStat[];
  episodes: number[];
  players: Player[];
  characters: Character[];
  aliases: string[];
  franchise: Franchise | null;
  visible: boolean;
  createdAt: number;
  updatedAt: number;
};

export type FeedCard = Pick<
  Media,
  | 'id'
  | 'format'
  | 'kind'
  | 'title'
  | 'originalTitle'
  | 'year'
  | 'poster'
  | 'posterOriginal'
  | 'description'
  | 'ageRating'
  | 'rating'
  | 'votes'
  | 'status'
  | 'genres'
  | 'externalIds'
> & {
  addedAt: number | null;
  lastEpisode: number | null;
  firstEpisode?: number | null;
  lastSeason?: number | null;
  lastSeasonEpisode?: number | null;
  addedFrom?: number | null;
  addedTo?: number | null;
  site: Site;
};

export type FeedPage = { items: FeedCard[]; total: number; generatedAt: number };

export type LocalizedText = { ru: string; uk: string; en: string };

export type CollectionSeed = {
  key: string;
  titles: LocalizedText;
  descriptions: LocalizedText;
};

export type CollectionRecord = {
  id: number;
  key: string;
  titles: LocalizedText;
  descriptions: LocalizedText;
  covers: string[];
  size: number;
  createdAt: number;
  updatedAt: number;
};

export type CollectionDetailRecord = CollectionRecord & { items: FeedCard[] };

export type Facets = {
  ageRatings: string[];
  formats: MediaFormat[];
  kinds: MediaKind[];
  statuses: MediaStatus[];
  genres: string[];
  tags: string[];
  countries: string[];
};

export type UpdateItem = {
  id: number;
  kind: MediaKind;
  format: MediaFormat | null;
  title: string;
  poster: string | null;
  posterOriginal?: string | null;
  season: number | null;
  episode: number | null;
  provider: string;
  addedAt: number;
};

export type Signal = {
  source: string;
  position: number;
  weight: number;
  capturedAt: number;
};

export type Candidate = {
  key: string;
  externalIds: ExternalIds;
  kind: MediaKind;
  format: MediaFormat | null;
  title: string;
  originalTitle: string | null;
  year: number | null;
  poster: string | null;
  description: string | null;
  ageRating: string | null;
  status: MediaStatus;
  rating: number | null;
  votes: number | null;
  releaseDate: string | null;
  genres: string[];
  tags: string[];
  countries: string[];
  signals: Signal[];
};

export type FeedInput = {
  id: number;
  key: string;
  kind: MediaKind;
  year: number | null;
  releaseDate: string | null;
  rating: number | null;
  votes: number | null;
  status: MediaStatus;
  createdAt: number;
  lastPlayerAt: number | null;
  signals: Signal[];
};

export type SearchDocument = {
  id: number;
  kind: MediaKind;
  library: Library;
  format: MediaFormat | null;
  title: string;
  originalTitle: string | null;
  aliases: string[];
  year: number | null;
  poster: string | null;
  posterOriginal?: string | null;
  rating: number | null;
  votes: number | null;
  genres: string[];
  tags?: string[];
  countries?: string[];
  ageRating?: string | null;
  status?: string | null;
};

export type SearchQuery = {
  q: string;
  page: number;
  limit: number;
  yearFrom?: number | null;
  yearTo?: number | null;
  genres?: string[];
  tags?: string[];
  countries?: string[];
  kind?: string | null;
  site?: Site | 'all';
  ageRatings?: string[];
  statuses?: string[];
  formats?: string[];
};

export type SearchHit = {
  id: number;
  kind: MediaKind;
  format: MediaFormat | null;
  title: string;
  year: number | null;
  poster: string | null;
  posterOriginal?: string | null;
  rating: number | null;
  votes: number | null;
  genres: string[];
  site: Site;
  score: number;
};

export type SearchPage = {
  items: SearchHit[];
  total: number;
};
