# NeoWatch API agent guide

## Repository

Read-only catalog API for two sites plus an ingest job that fills it. One domain core,
adapters for every side effect, a node HTTP server, and a CLI that runs the stages on a
schedule. Both talk to the same Postgres database and an optional Valkey cache. The API
never writes; ingest only writes.

`src/core/` is the domain and has no I/O. `src/adapters/` owns every effect.
`src/cli/` is both entry points (serve and stages). `tests/` runs against Postgres
schemas created per test.

| Path                                    | Purpose                                                                                            |
| --------------------------------------- | -------------------------------------------------------------------------------------------------- |
| `core/domain.ts`                        | types, `FEEDS`, `SITES`, `LIBRARIES`, `libraryFor`, `siteForLibrary`                               |
| `core/pipeline.ts`                      | collect, enrich pending keys, write, rank                                                          |
| `core/catalog.ts`                       | crawl the player catalog into `provider_item`, incremental by date                                 |
| `core/seed.ts`                          | match catalog rows by tmdb/imdb/kp into media, attach players                                      |
| `core/posters.ts`                       | backfill missing posters from Kinopoisk then TMDB, re-enable filled titles                         |
| `core/art.ts`                           | backfill missing TMDB synopses, backdrops, genres, rating and year, promote a longer provider text |
| `core/harvest.ts`                       | full-catalog pass for one source                                                                   |
| `core/rank.ts`                          | materializes `popular`, `top250`, `fresh`                                                          |
| `core/normalize.ts`                     | dedupe key, visibility, format and image normalization                                             |
| `core/players.ts`                       | translation aliases and hidden player UI parameters                                                |
| `core/stills.ts`                        | episode image pipeline and source routing                                                          |
| `core/seasons.ts`                       | refill seasons and episodes from the Alloha player page                                            |
| `core/filters.ts`                       | feed filters used after the read                                                                   |
| `adapters/http/`                        | app, zod schemas, routes, response envelope, image proxy                                           |
| `adapters/pg/`                          | schema, migrate, `read/*`, `write/*`, facades                                                      |
| `workers/ingest/`                       | stage table and context wiring shared by both entry points                                         |
| `cli/ingest.ts`                         | node entry: `npm run ingest -- <stage>[,<stage>]`                                                  |
| `adapters/yani/`                        | anime catalog                                                                                      |
| `adapters/tmdb/`                        | movie and tv feeds, ids, genres, countries, stills, themes                                         |
| `adapters/shikimori/`                   | rating lists and character art                                                                     |
| `adapters/tenrai/`                      | fallback character art                                                                             |
| `adapters/alloha/`, `adapters/collaps/` | movie and tv players                                                                               |
| `adapters/alloha/catalog.ts`            | `list=1&page=N` player catalog, 30 rows per page                                                   |
| `adapters/vibix/`                       | extra players, by kp/imdb and by anime title search                                                |
| `adapters/kodik/`                       | episode stills and fallback art                                                                    |

## Rules

Explicit user instructions override these defaults.

- Dependencies point inward. `core` never imports `adapters` or `workers`; add a port in
  `core/ports.ts` and implement it in an adapter.
- Parse external input with zod at the boundary: HTTP in `adapters/http/schemas.ts`,
  upstream payloads in each adapter's `schema.ts`. Derive types with `z.infer`.
- Expected failures are `Result<T, E>`. Throw only on programmer errors, wrap throwing
  code with `attempt()`. Public functions returning `Result` declare the type.
- `type`, never `interface`. `import type`. No `any`, no `!`, no `@ts-ignore`.
  `exactOptionalPropertyTypes` and `noUncheckedIndexedAccess` are on: build optional
  objects conditionally, narrow `rows[0]` before use.
- One file, one responsibility, target ~200 lines. Keep the `read/*` and `write/*` splits.
  Barrels are only the facades: `pg/catalog.ts`, `media.ts`, `readers.ts`, `writers.ts`,
  wired by `store.ts`.
- No comments unless they explain a hidden invariant. Reasoning goes in the reply.
- No secrets, tokens or private URLs in code, tests, fixtures or docs. Configuration
  comes from `.env`; it stays gitignored. Never print a secret value. The API needs
  `DATABASE_URL`; `VALKEY_URL` is optional and only makes reads faster. `ADMIN_TOKEN`
  guards manual stages.
- Edit files with the editor tools, never python/sed/heredoc rewrites.
- Never commit `catalog.db` or generated output.
- Commit only when asked. Subject line only.

## Data

- `media` holds one row per title. Responses expose `public_id` as `id`; the internal
  `key` only dedupes and never leaks. `kind` is the media type; `library` is the site
  that owns the row (`neowatch`, `neoani`, `neodrama`). Eastern tv is `kind = 'dorama'`
  in `neodrama`, so both current sites hide it until NeoDrama exists.
- External ids live in `media_external`: `yani`, `shikimori`, `mal`, `kp`, `imdb`,
  `tmdb`. AniList is not used.
- Ratings in `media_rating`, players in `media_source`, characters in `media_character`,
  franchise in `franchise`/`franchise_entry`, signals in `media_signal`, feeds in
  `media_feed`, stills in `media_episode_image`. `provider_item` mirrors the player
  catalog and records `matched_at`, `attempts` and `retry_at`, so unmatched rows are
  retried on a backoff instead of being dropped.
- Dedupe prefers yani → shikimori → kp → imdb → tmdb and falls back to a normalized
  `title_year_slug` key only when no id exists (`canonicalKey`). Enrichment matches by
  ids, except the Vibix anime search, which is title-based because anime often has no
  kp/imdb.
- Visible means a poster plus one player with a non-empty translation and an `https://`
  URL (`isVisible`); `anons` titles are visible without a player. Characters without an
  image are dropped. A title that stays invisible increments `misses` and gets a
  `retry_at` backoff; at six misses it is `dead` and ingest skips it. `prune` deletes
  rows that stayed dead for 180 days.
- Adapters cap player lists at 300 and character lists at 100.
- Formats are `TV|MOVIE|ONA|OVA|SPECIAL|SHORT_TV|SHORT_MOVIE`. Format never hides a
  title; only a missing poster or player does.
- Feeds are materialized during ingest: `popular` from decayed anime signals and the
  TMDB weekly list for movies, `top250` from a Bayesian anime rating (prior 25 000,
  minimum 1 000 votes) and the TMDB all-time top list, `fresh` by the date a player
  appeared. Movie order is the TMDB list position; a row without a player never enters
  a feed. `facet` keeps one precomputed filter payload per site, rewritten at the end of
  the `feeds` stage, so `/facets` never rescans the catalog.
- `media_episode_image` is keyed `(media_id, season, episode)`. `season = 0` means "no
  season information", valid as a fallback everywhere and losing to a real season.
- Episode ranges `addedFrom`/`addedTo` count only `added_at > 0`. Vibix writes
  `added_at = 0` and never widens a range.
- Player URLs are rewritten in `core/players.ts`: canonical translations, Kodik
  `translations=false, only_season=true, only_episode=true`, Alloha
  `hidden=season,episode,translation`. New rewrites go there, not at call sites.
- Writes are idempotent upserts; rerunning a stage must not duplicate rows.
- Migrations are additive and idempotent: check `information_schema.columns` before
  altering with `ADD COLUMN IF NOT EXISTS`. Epoch columns are `BIGINT`, ids `INTEGER`.

## Sources

| Source                   | Used for                                                                              |
| ------------------------ | ------------------------------------------------------------------------------------- |
| YummyTV (`YANI_API_URL`) | full anime catalog: Russian titles, ratings, players, dates                           |
| `shikimori.rip`          | rating lists and rankings                                                             |
| `shikimori.one`          | character roles with real artwork                                                     |
| Tenrai                   | fallback character artwork                                                            |
| TMDB                     | movie and tv feeds, ids, genres, countries, backdrops, posters, season stills, themes |
| Alloha                   | movie and tv players and voiceovers                                                   |
| Collapse                 | extra movie and tv players                                                            |
| Vibix                    | extra players, kp/imdb match and anime title search                                   |
| Kodik                    | episode stills, fallback artwork                                                      |

## Ingest

`npm run ingest -- <stage>[,<stage>]` runs stages in order and keeps going after a
failure, exiting non-zero if any stage failed. Configuration comes from `.env`, or from
the job environment in Actions.

| Stage         | When      | Work                                                                                              |
| ------------- | --------- | ------------------------------------------------------------------------------------------------- |
| `catalog`     | both runs | crawl the Alloha `list=1&page=N` catalog, stop on the date cursor                                 |
| `seed`        | both runs | match catalog rows into media and attach players, retry missed rows                               |
| `posters`     | nightly   | fill missing posters from Kinopoisk then TMDB, re-enable filled titles                            |
| `pipeline`    | night     | collect, dedupe, enrich pending keys, write, rank                                                 |
| `feeds`       | both runs | re-materialize the three feeds from existing rows                                                 |
| `anime`       | nightly   | harvest the full YummyTV catalog (340 pages of 50)                                                |
| `movies`      | nightly   | collect TMDB weekly and all-time pages, enrich ids and artwork                                    |
| `collections` | nightly   | discover thematic collections with ru/uk/en titles                                                |
| `vibix`       | manual    | attach Vibix players without touching other fields                                                |
| `stills`      | manual    | anime and dorama from Kodik, everything else from TMDB, Kodik fallback                            |
| `art`         | nightly   | fill missing synopses, backdrops, genres, rating and year from TMDB, promote longer provider text |
| `seasons`     | manual    | refill Alloha seasons and episodes from the player page                                           |
| `prune`       | nightly   | delete titles that stayed dead for 180 days                                                       |

`.github/workflows/ingest.yml` runs the nightly full pass (03:00 MSK) and a lighter
`catalog,seed,pipeline,feeds` refresh (15:00 MSK); `workflow_dispatch` takes a
comma-separated `stages` input. The ingest worker keeps `POST /?stage=` behind
`x-admin-token` as a remote trigger, answering 401 without the token, 400 for an unknown
stage and 502 with `{ success: false, error }` when a stage fails.

`catalog` fetches newest-first pages of 30 and stops once a whole batch is older than
the stored `catalog:<provider>:newest` cursor. The first nightly run of each month adds
`CATALOG_FULL=1` and re-reads the whole catalog, so old titles stay covered; either way
the upserts are idempotent. `seed` reads only provider rows that are unmatched and
outside their retry window, so a nightly run re-examines just the tail; it creates a
media row from the catalog item itself, players included, so no per-title player
lookup is needed. `posters` picks provider rows without a poster that have a kp or TMDB
id, checks the Kinopoisk CDN first (`/images/film_big/{kp}.jpg`, placeholders rejected),
falls back to TMDB, and records `poster_checked_at` even when nothing was found, so a
run never retries the same miss. `movies` no
longer looks every title up in the player API: the pipeline reuses `readProviderPlayers`
from `provider_item` and only falls back to a remote enricher for a title the catalog
does not know yet.

Every stage answers `{ stage, candidates, enriched, visible, feeds }`. A failing source
is logged and skipped, never aborts the others.

Each scheduled run ends with `npm run dump`, writing a gzipped `pg_dump` to the private
R2 key `backups/catalog-<date>.sql.gz` when the `R2_*` keys are set. The dump covers the
whole database schema. Restore with `npm run restore -- <file>` into an empty database;
it pipes the file through `psql`.

## HTTP

Envelope is always `{ success: true, data }` or `{ success: false, error }`.

- `GET /api/v1/health`
- `GET /api/v1/catalog/lists/:feed?page=&limit=&site=` with aliases `views_count -> popular`,
  `top_rating|imdb_rating -> top250`, `created_at -> fresh`
- `GET /api/v1/catalog/browse?sort=&page=&limit=&site=&kind=&yearFrom=&yearTo=&genre=&format=&ageRating=&status=`
  is the catalog the sites page through; `sort` is `popular|top250|fresh`, unknown filters are ignored.
  `top250` needs votes (1000 for anime, 50 for the rest) so unrated titles never top the list
- `GET /api/v1/catalog/updates?limit=&site=`
- `GET /api/v1/catalog/facets?site=`
- `GET /api/v1/catalog/search?q=&page=&limit=&yearFrom=&yearTo=&genre=&kind=&ageRating=&status=&format=&tag=&country=&site=`
- `GET /api/v1/catalog/media/:id`
- `GET /api/v1/catalog/external/:provider/:id`, `/external/batch?provider=&ids=&titles=`
- `GET /api/v1/catalog/similar/:id`
- `GET /api/v1/catalog/collections`, `/collections/:id`, `/collections/movies`, `/collections/movies/:key`
- `GET /api/v1/catalog/schedule?days=&site=`, `days` 1–31, default 14
- `GET /image/:provider/:type[/:size]/:key`, whitelisted hosts and sizes only

`site` is `all | neoani | neowatch`; `limit` caps at 100. `all` means both current
libraries and never `neodrama`. The feed narrows by `library` in SQL and recounts with
`COUNT(*)`, then `core/filters.ts` drops non-Japanese genres for `neoani` in memory, so a
page can be shorter than `limit`. Lists, search, collections and schedule cache in Valkey
for 120 s with `stale-while-revalidate=600`; without `VALKEY_URL` or with
`CACHE_ENABLED=false` the route runs uncached and stays correct, just slower.

## Search

Search is a SQL query in `adapters/pg/read/search.ts`, no index artifact and no extra
state. Postgres `ILIKE` folds Cyrillic case, so each query token becomes an `ILIKE` with
`%` around it (`escapeLike` keeps `%`, `_` and `\` literal), and the token must match one
of `title`, `original_title`, `aliases` or `genres`. Filters are plain SQL. Ranking is
`CASE` over exact title, title prefix and word start, then rating, year and id. Total
comes from `COUNT(*) OVER ()`. That is one full scan per token; a new searchable field
means adding it to the `OR` list.

## Checks

```sh
npm run typecheck
npm test
npm run lint
```

- Tests create a temporary Postgres schema from `tests/helpers/db.ts` on
  `TEST_DATABASE_URL` (falling back to `DATABASE_URL`) and never touch the network;
  stub `fetch` for adapters. Use the exported `NOW`.
- A bug fix starts with a failing test. Routes get a case in `tests/http.test.ts`, store
  behavior in the matching suite. No sleeps, no retries, no order dependence.
- Dev server: `npm run dev:local` (needs `DATABASE_URL`; the cache is optional).
- Ingest against a real database is never part of a check: `npm run ingest -- pipeline`
  needs `.env` and writes to Postgres.

## Traps

- A scheduled workflow only fires on the default branch.
- Never publish a catalog dump as an Actions artifact: the repository is public and
  the dump contains third-party descriptions and player links. Dumps go to the
  private R2 bucket only.
- Keep the ingest workflow on `schedule` and `workflow_dispatch` only. A
  `pull_request` trigger would hand repository secrets to code from a fork.
- Reading and writing the catalog database goes through `adapters/pg/client.ts`, which
  maps `?`/`@name` placeholders to `$n` and runs `batch` in one transaction. `int8` and
  `numeric` come back as `Number`, `json`/`jsonb` as a raw string, so `text()` and
  `JSON.parse` keep working.
- R2 holds only the nightly SQL dump (`npm run dump`). The search has no snapshot there.
- The node CLI reads `.env` as plain `KEY=value` and silently ignores a missing file.
- The image proxy silently 404s unknown hosts and sizes. A new upstream means editing
  `UPSTREAMS` in `adapters/http/image.ts` and the frontend `imageSrc` helper.
- An empty translation makes a player invisible; normalize through `core/players.ts`.
- Collection titles are stored as ru/uk/en. The `collections/movies` routes show
  `titles.ru`, and a missing Russian title stays an empty string.
- Schedule answers a padded window; the client picks its local days.
