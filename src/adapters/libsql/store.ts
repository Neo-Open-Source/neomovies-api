import type { Store } from '../../core/ports';
import type { Sql } from './client';
import * as readers from './readers';
import * as writers from './writers';

export function createStore(sql: Sql, now: () => number = Date.now): Store {
  return {
    migrate: () => readers.migrate(sql),
    upsertCandidates: (candidates) => writers.upsertCandidates(sql, candidates, now()),
    upsertDetails: (items) => writers.upsertDetails(sql, items, now()),
    appendPlayers: (items, at) => writers.appendPlayers(sql, items, at),
    readStillsTargets: (limit) => readers.readStillsTargets(sql, limit),
    writeEpisodeImages: (items) => writers.writeEpisodeImages(sql, items),
    readFeedInputs: () => readers.readFeedInputs(sql),
    readUpdates: (limit, site) => readers.readUpdates(sql, limit, site),
    readFacets: (site) => readers.readFacets(sql, site),
    readCollections: () => readers.readCollections(sql),
    readCollection: (key) => readers.readCollection(sql, key),
    writeCollection: (key, titles, descriptions, mediaIds, at) =>
      writers.writeCollection(sql, key, titles, descriptions, mediaIds, at),
    readSearchDocuments: () => readers.readSearchDocuments(sql),
    readSimilarCandidates: () => readers.readSimilarCandidates(sql),
    readSchedule: (from, to, site) => readers.readSchedule(sql, from, to, site),
    findMediaByExternal: (provider, id) => readers.findMediaByExternal(sql, provider, id),
    findMediaByExternalBatch: (provider, ids, titles) =>
      readers.findMediaByExternalBatch(sql, provider, ids, titles),
    replaceFeed: (feed, ids, at) => writers.replaceFeed(sql, feed, ids, at),
    readFeed: (feed, page, limit, site) => readers.readFeed(sql, feed, page, limit, site),
    readMedia: (id) => readers.readMedia(sql, id),
    readPendingKeys: (limit, prefixes) => readers.readPendingKeys(sql, limit, prefixes ?? []),
    readState: (key) => readers.readState(sql, key),
    writeState: (key, value, at) => writers.writeState(sql, key, value, at),
  };
}
