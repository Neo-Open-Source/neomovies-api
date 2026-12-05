import type { Store } from '../../core/ports';
import type { Sql } from './client';
import * as readers from './readers';
import * as writers from './writers';

export function createStore(sql: Sql, now: () => number = Date.now): Store {
  return {
    migrate: () => readers.migrate(sql),
    upsertCandidates: (candidates) => writers.upsertCandidates(sql, candidates, now()),
    seedCandidates: (candidates, taken) => writers.seedCandidates(sql, candidates, now(), taken),
    readPublicIds: () => writers.readPublicIds(sql),
    upsertDetails: (items) => writers.upsertDetails(sql, items, now()),
    appendPlayers: (items, at, known) => writers.appendPlayers(sql, items, at, known),
    readStillsTargets: (limit, ids) => readers.readStillsTargets(sql, limit, ids),
    readSeasonTargets: (limit) => readers.readSeasonTargets(sql, limit),
    readArtTargets: (limit, ids) => readers.readArtTargets(sql, limit, ids),
    writeArt: (patches) => writers.writeArt(sql, patches, now()),
    replaceSeasonPlayers: (mediaId, players) => writers.replaceSeasonPlayers(sql, mediaId, players),
    refreshPlayerMeta: (mediaIds) => writers.refreshPlayerMeta(sql, mediaIds, now()),
    writeEpisodeImages: (items) => writers.writeEpisodeImages(sql, items),
    readFeedInputs: () => readers.readFeedInputs(sql),
    readUpdates: (limit, site) => readers.readUpdates(sql, limit, site),
    readFacets: (site) => readers.readFacets(sql, site),
    refreshFacets: (at) => writers.refreshFacets(sql, at),
    readCollections: () => readers.readCollections(sql),
    readCollection: (key) => readers.readCollection(sql, key),
    writeCollection: (key, titles, descriptions, mediaIds, at) =>
      writers.writeCollection(sql, key, titles, descriptions, mediaIds, at),
    search: (query) => readers.readSearch(sql, query),
    readSimilarCandidates: (query) => readers.readSimilarCandidates(sql, query),
    readSchedule: (from, to, site) => readers.readSchedule(sql, from, to, site),
    findMediaByExternal: (provider, id) => readers.findMediaByExternal(sql, provider, id),
    findMediaByExternalBatch: (provider, ids, titles) =>
      readers.findMediaByExternalBatch(sql, provider, ids, titles),
    replaceFeed: (feed, ids, at) => writers.replaceFeed(sql, feed, ids, at),
    readFeed: (feed, page, limit, site) => readers.readFeed(sql, feed, page, limit, site),
    readBrowse: (query) => readers.readBrowse(sql, query),
    readMedia: (id, options) => readers.readMedia(sql, id, options),
    readDetail: (id) => readers.readDetail(sql, id),
    readEpisodePage: (id, query) => readers.readEpisodePage(sql, id, query),
    readEpisodeImages: (id, query) => readers.readEpisodeImages(sql, id, query),
    upsertProviderItems: (provider, items, at) =>
      writers.upsertProviderItems(sql, provider, items, at),
    readProviderPlayers: (ids) => readers.readProviderPlayers(sql, ids),
    readProviderTargets: (provider, limit, at) =>
      readers.readProviderTargets(sql, provider, limit, at ?? now()),
    readPosterTargets: (limit) => readers.readPosterTargets(sql, limit),
    writePosters: (items) => writers.writePosters(sql, items, now()),
    markFilled: () => writers.markFilled(sql, now()),
    readMediaKeysByExternal: (provider, ids) => readers.readMediaKeysByExternal(sql, provider, ids),
    markProviderMatched: (provider, ids, at) => writers.markProviderMatched(sql, provider, ids, at),
    markProviderMissed: (provider, ids, at) => writers.markProviderMissed(sql, provider, ids, at),
    markVisible: (keys) => writers.markVisible(sql, keys),
    pruneDead: (before) => writers.pruneDead(sql, before),
    readPendingKeys: (limit, prefixes, at) =>
      readers.readPendingKeys(sql, limit, prefixes ?? [], at ?? now()),
    readState: (key) => readers.readState(sql, key),
    readVisibleIds: (limit) => readers.readVisibleIds(sql, limit),
    readPlayableIds: (limit) => readers.readPlayableIds(sql, limit),
    writeState: (key, value, at) => writers.writeState(sql, key, value, at),
  };
}
