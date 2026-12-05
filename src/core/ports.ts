import type { DetailPayload } from './detail-page';
import type {
  Candidate,
  CollectionDetailRecord,
  CollectionRecord,
  EpisodeImage,
  ExternalIds,
  Facets,
  Feed,
  FeedCard,
  FeedInput,
  LocalizedText,
  Media,
  MediaDetail,
  MediaKind,
  Player,
  PosterTarget,
  ProviderItem,
  ScheduleItem,
  SearchPage,
  SearchQuery,
  Site,
  UpdateItem,
} from './domain';
import type { BrowseQuery, FeedFilter } from './filters';
import type { Result } from './result';
import type { SimilarCandidate, SimilarQuery } from './similar';

export type MediaReadOptions = {
  season?: number | 'auto';
  episode?: number;
  players?: boolean;
};

export type StillsQuery = {
  season: number | null;
  from?: number;
  to?: number;
};

export type EpisodePageQuery = {
  season?: number | null;
  from?: number;
  limit?: number;
};

export type EpisodePage = {
  season: number | null;
  seasons: number[];
  totalSeasons: number | null;
  total: number;
  next: number | null;
  banner: string | null;
  bannerOriginal: string | null;
  items: {
    number: number;
    image: string | null;
    original: string | null;
    available: boolean;
  }[];
};

export type Cache = {
  get(key: string): Promise<string | null>;
  set(key: string, value: string, ttlSeconds: number): Promise<void>;
  close(): Promise<void>;
};

export type Store = {
  migrate(): Promise<Result<void>>;
  upsertCandidates(candidates: readonly Candidate[]): Promise<Result<number>>;
  seedCandidates(
    candidates: readonly Candidate[],
    taken: Set<number>,
  ): Promise<Result<Map<string, number>>>;
  readPublicIds(): Promise<Result<Set<number>>>;
  upsertDetails(
    items: readonly { key: string; detail: MediaDetail; visible: boolean }[],
  ): Promise<Result<number>>;
  appendPlayers(
    items: readonly { key: string; players: readonly Player[] }[],
    at: number,
    known?: ReadonlyMap<string, number>,
  ): Promise<Result<number>>;
  readStillsTargets(limit: number, ids?: readonly number[]): Promise<Result<StillsTarget[]>>;
  readSeasonTargets(limit: number): Promise<Result<SeasonTarget[]>>;
  readArtTargets(limit: number, ids?: readonly number[]): Promise<Result<ArtTarget[]>>;
  writeArt(patches: readonly ArtPatch[]): Promise<Result<number>>;
  replaceSeasonPlayers(mediaId: number, players: readonly Player[]): Promise<Result<number>>;
  refreshPlayerMeta(mediaIds: readonly number[]): Promise<Result<void>>;
  writeEpisodeImages(
    items: readonly { key: string; images: readonly EpisodeImage[] }[],
  ): Promise<Result<number>>;
  readFeedInputs(): Promise<Result<FeedInput[]>>;
  readUpdates(limit: number, site: Site | 'all'): Promise<Result<UpdateItem[]>>;
  readFacets(site: Site | 'all'): Promise<Result<Facets>>;
  refreshFacets(at: number): Promise<Result<void>>;
  readCollections(): Promise<Result<CollectionRecord[]>>;
  readCollection(key: string): Promise<Result<CollectionDetailRecord | null>>;
  writeCollection(
    key: string,
    titles: LocalizedText,
    descriptions: LocalizedText,
    mediaIds: readonly number[],
    at: number,
  ): Promise<Result<number>>;
  search(query: SearchQuery): Promise<Result<SearchPage>>;
  readSimilarCandidates(query: SimilarQuery): Promise<Result<SimilarCandidate[]>>;
  findMediaByExternal(provider: string, id: string): Promise<Result<FeedCard | null>>;
  findMediaByExternalBatch(
    provider: string,
    ids: readonly number[],
    titles: readonly string[],
  ): Promise<Result<FeedCard[]>>;
  readSchedule(from: number, to: number, site: Site | 'all'): Promise<Result<ScheduleItem[]>>;
  replaceFeed(feed: Feed, ids: readonly number[], at: number): Promise<Result<void>>;
  readFeed(
    feed: Feed,
    page: number,
    limit: number,
    site?: FeedFilter,
  ): Promise<Result<{ items: FeedCard[]; total: number; generatedAt: number }>>;
  readBrowse(query: BrowseQuery): Promise<Result<{ items: FeedCard[]; total: number }>>;
  readMedia(id: number, options?: MediaReadOptions): Promise<Result<Media | null>>;
  readVisibleIds(limit: number): Promise<Result<number[]>>;
  readPlayableIds(limit: number): Promise<Result<number[]>>;
  readDetail(id: number): Promise<Result<DetailPayload | null>>;
  readEpisodePage(id: number, query: EpisodePageQuery): Promise<Result<EpisodePage | null>>;
  readEpisodeImages(id: number, query: StillsQuery): Promise<Result<EpisodeImage[]>>;
  readPendingKeys(
    limit: number,
    prefixes?: readonly string[],
    now?: number,
  ): Promise<Result<string[]>>;
  upsertProviderItems(
    provider: string,
    items: readonly ProviderItem[],
    at: number,
  ): Promise<Result<number>>;
  readProviderPlayers(ids: {
    tmdb: readonly number[];
    imdb: readonly string[];
    kp: readonly number[];
  }): Promise<Result<Map<string, Player[]>>>;
  readProviderTargets(
    provider: string,
    limit: number,
    now?: number,
  ): Promise<Result<ProviderItem[]>>;
  readPosterTargets(limit: number): Promise<Result<PosterTarget[]>>;
  writePosters(
    items: readonly { target: PosterTarget; poster: string | null; checked: boolean }[],
  ): Promise<Result<number>>;
  markFilled(): Promise<Result<number>>;
  readMediaKeysByExternal(
    provider: string,
    ids: readonly string[],
  ): Promise<Result<Map<string, string>>>;
  markProviderMatched(provider: string, ids: readonly string[], at: number): Promise<Result<void>>;
  markProviderMissed(provider: string, ids: readonly string[], at: number): Promise<Result<void>>;
  markVisible(keys: readonly string[]): Promise<Result<number>>;
  pruneDead(before: number): Promise<Result<number>>;
  readState(key: string): Promise<Result<string | null>>;
  writeState(key: string, value: string, at: number): Promise<Result<void>>;
};

export type CandidateSource = {
  readonly name: string;
  list(kind: Feed, page: number, limit: number): Promise<Result<readonly Candidate[]>>;
};

export type Enricher = {
  readonly name: string;
  enrich(candidate: Candidate): Promise<Result<MediaDetail>>;
};

export type SeasonEpisodes = {
  season: number;
  episodes: number[];
};

export type SeasonFile = {
  season: number;
  episode: number;
  translation: string;
  translationId: number;
};

export type SeasonTarget = {
  id: number;
  key: string;
  url: string;
  seasons: number;
  episodes: number;
  addedAt: number;
};

export type SeasonsSource = {
  files(url: string): Promise<Result<SeasonFile[]>>;
};

export type StillsTarget = {
  key: string;
  kind: MediaKind;
  externalIds: ExternalIds;
  title: string;
  originalTitle: string | null;
  year: number | null;
  episodes: number[];
  seasons: SeasonEpisodes[];
  images: number;
};

export type ArtTarget = {
  id: number;
  kind: MediaKind;
  tmdb: number;
  description: string | null;
  banner: string | null;
  providerDescription: string | null;
  genres: number;
  rating: number | null;
  votes: number | null;
  year: number | null;
  runtime: number | null;
};

export type ArtDetail = {
  overview: string | null;
  backdrop: string | null;
  genres: readonly string[];
  rating: number | null;
  votes: number | null;
  year: number | null;
  runtime: number | null;
};

export type ArtPatch = {
  id: number;
  description: string | null;
  banner: string | null;
  genres: readonly string[] | null;
  rating: number | null;
  votes: number | null;
  year: number | null;
  runtime: number | null;
};

export type ArtSource = {
  detail(kind: 'tv' | 'movie', tmdb: number): Promise<Result<ArtDetail>>;
};

export type LogEvent = {
  stage: string;
  source: string;
  level: 'info' | 'warn';
  message: string;
};

export type Logger = (event: LogEvent) => void;
