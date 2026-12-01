import type {
  Candidate,
  ExternalIds,
  Feed,
  MediaDetail,
  MediaStatus,
  Player,
  Rating,
} from '../../core/domain';
import { emptyDetail, emptyExternalIds } from '../../core/domain';
import { proxyImage } from '../../core/image-proxy';
import { canonicalKey, imageUrl, normalizeFormat, normalizeTitle } from '../../core/normalize';
import { canonicalTranslation, hiddenPlayerUi } from '../../core/players';
import type { CandidateSource, Enricher } from '../../core/ports';
import { fail, ok, type Result } from '../../core/result';
import { fetchJson } from '../http/fetch-json';
import { YaniDetailSchema, type YaniListItem, YaniListSchema, YaniVideosSchema } from './schemas';

const MAX_PLAYERS = 300;

const SORTS: Record<Feed, string> = { popular: 'views', top250: 'top', fresh: 'id' };
const SIGNALS: Record<Feed, string> = {
  popular: 'yani-views',
  top250: 'yani-top',
  fresh: 'yani-id',
};

export type YaniConfig = {
  baseUrl: string;
  appToken: string;
  now: () => number;
};

function positive(value: number): number | null {
  return value > 0 ? value : null;
}

function status(alias: string): MediaStatus {
  if (alias.includes('announce') || alias === 'anons') return 'anons';
  if (alias.includes('ongoing') || alias === 'release') return 'ongoing';
  return 'released';
}

function ageRating(raw: string): string | null {
  const value = raw.trim();
  if (value === '' || value.toLowerCase() === 'unknown') return null;
  return value;
}

function poster(item: { poster: YaniListItem['poster'] }, baseUrl: string): string | null {
  const raw =
    item.poster.fullsize ??
    item.poster.big ??
    item.poster.medium ??
    item.poster.small ??
    item.poster.mega ??
    item.poster.huge;
  return imageUrl(raw, baseUrl);
}

function toCandidate(
  item: YaniListItem,
  feed: Feed,
  position: number,
  config: YaniConfig,
): Candidate {
  const remote = item.remote_ids;
  const ids: ExternalIds = {
    ...emptyExternalIds(),
    yani: positive(item.anime_id),
    shikimori: positive(remote.shikimori_id),
    mal: positive(remote.myanimelist_id),
    kp: positive(remote.kp_id),
  };
  const year = positive(item.year);
  const rank =
    feed === 'top250' && item.top !== null ? (positive(item.top.global) ?? position) : position;
  return {
    key: canonicalKey(ids, item.title, year),
    externalIds: ids,
    kind: 'anime',
    format: normalizeFormat(item.type.alias),
    title: item.title,
    originalTitle: null,
    year,
    poster: poster(item, config.baseUrl),
    description: item.description,
    ageRating: ageRating(item.min_age.title),
    status: status(item.anime_status.alias),
    rating: positive(item.rating.average),
    votes: positive(item.rating.counters),
    releaseDate: null,
    genres: item.genres.map((genre) => genre.title).filter((title) => title !== ''),
    tags: item.genres
      .map((genre) => genre.title)
      .filter((title) => title !== '')
      .slice(3),
    countries: [],
    signals: [{ source: SIGNALS[feed], position: rank, weight: 1, capturedAt: config.now() }],
  };
}

export function createYaniSource(config: YaniConfig): CandidateSource & Enricher {
  const headers = { 'X-Application': config.appToken, Lang: 'ru', 'User-Agent': 'NeoWatch/5.0' };
  const baseUrl = config.baseUrl.replace(/\/$/, '');

  return {
    name: 'yani',

    async list(kind: Feed, page: number, limit: number): Promise<Result<readonly Candidate[]>> {
      const query = new URLSearchParams({
        sort: SORTS[kind],
        sort_forward: 'false',
        limit: String(limit),
        offset: String((page - 1) * limit),
      });
      const result = await fetchJson(`${baseUrl}/anime?${query.toString()}`, YaniListSchema, {
        headers,
      });
      if (!result.ok) return fail(result.error);
      return ok(
        result.value.response.map((item, index) =>
          toCandidate(item, kind, (page - 1) * limit + index + 1, config),
        ),
      );
    },

    async enrich(candidate: Candidate): Promise<Result<MediaDetail>> {
      const id = candidate.externalIds.yani;
      if (id === null) return ok(emptyDetail());
      const [detailResult, videosResult, ukResult, enResult] = await Promise.all([
        fetchJson(`${baseUrl}/anime/${id}`, YaniDetailSchema, { headers }),
        fetchJson(`${baseUrl}/anime/${id}/videos`, YaniVideosSchema, { headers }),
        fetchJson(`${baseUrl}/anime/${id}`, YaniDetailSchema, {
          headers: { ...headers, Lang: 'uk' },
        }),
        fetchJson(`${baseUrl}/anime/${id}`, YaniDetailSchema, {
          headers: { ...headers, Lang: 'en' },
        }),
      ]);
      if (!detailResult.ok && !videosResult.ok) return fail(detailResult.error);

      const detail = emptyDetail();
      if (detailResult.ok) {
        const wire = detailResult.value.response;
        const remote = wire.remote_ids;
        detail.externalIds = {
          ...emptyExternalIds(),
          yani: positive(wire.anime_id),
          shikimori: positive(remote.shikimori_id),
          mal: positive(remote.myanimelist_id),
          kp: positive(remote.kp_id),
        };
        const ratings: Rating[] = [
          { source: 'yani', value: wire.rating.average, votes: Math.round(wire.rating.counters) },
          { source: 'kp', value: wire.rating.kp_rating, votes: Math.round(wire.rating.counters) },
          {
            source: 'shikimori',
            value: wire.rating.shikimori_rating,
            votes: Math.round(wire.rating.counters),
          },
          {
            source: 'mal',
            value: wire.rating.myanimelist_rating,
            votes: Math.round(wire.rating.counters),
          },
        ];
        detail.ratings = ratings.filter((rating) => rating.value > 0);
        detail.runtime = wire.duration > 0 ? wire.duration : null;
        detail.nextEpisodeAt = wire.episodes.next_date > 0 ? wire.episodes.next_date * 1_000 : null;
        detail.nextEpisode = wire.episodes.next_date > 0 ? wire.episodes.aired + 1 : null;
        detail.airedEpisodes = wire.episodes.aired > 0 ? wire.episodes.aired : null;
        detail.episodeImages = wire.random_screenshots.flatMap((entry) => {
          const original = imageUrl(entry.sizes.full ?? entry.sizes.small ?? null);
          if (original === null) return [];
          const episode = Number.parseInt(entry.episode, 10);
          const proxied = proxyImage(original);
          return [
            {
              episode: Number.isFinite(episode) ? episode : null,
              url: proxied?.url ?? original,
              original,
            },
          ];
        });
        detail.aliases = wire.other_titles.filter((title) => title.trim() !== '');
        detail.titleUk =
          ukResult.ok && ukResult.value.response.title !== ''
            ? ukResult.value.response.title
            : null;
        detail.titleEn =
          enResult.ok && enResult.value.response.title !== ''
            ? enResult.value.response.title
            : null;
        for (const title of [detail.titleUk, detail.titleEn]) {
          if (title !== null) detail.aliases.push(title);
        }
        if (wire.title !== '' && wire.title !== candidate.title) detail.aliases.push(wire.title);
        const root = normalizeTitle(wire.title || candidate.title).split(' ')[0] ?? '';
        const entries = wire.viewing_order
          .filter((item) => normalizeTitle(item.title).startsWith(root))
          .map((item, index) => ({
            title: item.title,
            year: positive(item.year),
            externalIds: { ...emptyExternalIds(), yani: positive(item.anime_id) },
            position: index + 1,
            relation: null,
            poster: poster(item, config.baseUrl),
          }));
        if (entries.length > 1)
          detail.franchise = { key: `yani_${id}`, title: wire.title || candidate.title, entries };
      }

      if (videosResult.ok) {
        const players: Player[] = [];
        for (const video of videosResult.value.response) {
          const url = hiddenPlayerUi(imageUrl(video.iframe_url) ?? '');
          if (url === '' || !url.startsWith('https://')) continue;
          const episode = Number.parseInt(video.number, 10);
          const seasonParam = new URL(url).searchParams.get('season');
          const season =
            seasonParam !== null && Number.isFinite(Number(seasonParam))
              ? Number(seasonParam)
              : null;
          players.push({
            provider: video.data.player || 'YummyTV',
            translation: canonicalTranslation(video.data.dubbing || 'Озвучка'),
            url,
            season,
            episode: Number.isFinite(episode) ? episode : null,
            addedAt: video.date > 0 ? video.date * 1_000 : 0,
          });
        }
        detail.players = players.sort((a, b) => b.addedAt - a.addedAt).slice(0, MAX_PLAYERS);
      }
      return ok(detail);
    },
  };
}
