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
  ScheduleItem,
  SearchDocument,
  SearchPage,
  SearchQuery,
  Site,
  UpdateItem,
} from './domain';
import type { FeedFilter } from './filters';
import type { Result } from './result';
import type { SimilarCandidate } from './similar';

export type Store = {
  migrate(): Promise<Result<void>>;
  upsertCandidates(candidates: readonly Candidate[]): Promise<Result<number>>;
  upsertDetails(
    items: readonly { key: string; detail: MediaDetail; visible: boolean }[],
  ): Promise<Result<number>>;
  appendPlayers(
    items: readonly { key: string; players: readonly Player[] }[],
    at: number,
  ): Promise<Result<number>>;
  readStillsTargets(limit: number): Promise<Result<StillsTarget[]>>;
  writeEpisodeImages(
    items: readonly { key: string; images: readonly EpisodeImage[] }[],
  ): Promise<Result<number>>;
  readFeedInputs(): Promise<Result<FeedInput[]>>;
  readUpdates(limit: number, site: Site | 'all'): Promise<Result<UpdateItem[]>>;
  readFacets(site: Site | 'all'): Promise<Result<Facets>>;
  readCollections(): Promise<Result<CollectionRecord[]>>;
  readCollection(key: string): Promise<Result<CollectionDetailRecord | null>>;
  writeCollection(
    key: string,
    titles: LocalizedText,
    descriptions: LocalizedText,
    mediaIds: readonly number[],
    at: number,
  ): Promise<Result<number>>;
  readSearchDocuments(): Promise<Result<SearchDocument[]>>;
  readSimilarCandidates(): Promise<Result<SimilarCandidate[]>>;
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
  readMedia(id: number): Promise<Result<Media | null>>;
  readPendingKeys(limit: number, prefixes?: readonly string[]): Promise<Result<string[]>>;
  readState(key: string): Promise<Result<string | null>>;
  writeState(key: string, value: string, at: number): Promise<Result<void>>;
};

export type SearchEngine = {
  save(documents: readonly SearchDocument[], at: number): Promise<Result<void>>;
  search(query: SearchQuery): Promise<Result<SearchPage>>;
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

export type LogEvent = {
  stage: string;
  source: string;
  level: 'info' | 'warn';
  message: string;
};

export type Logger = (event: LogEvent) => void;
