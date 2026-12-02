# NeoWatch API agent guide

## Repository

Read-only catalog API for two sites plus an ingest worker that fills it. One domain
core, adapters for every side effect, two Cloudflare Workers sharing a libSQL/Turso
database. The API never writes; the ingest worker only writes and rebuilds the search
snapshot in R2.

`src/core/` is the domain and has no I/O. `src/adapters/` owns every effect.
`src/workers/` are the two entry points. `tests/` runs against a temporary SQLite file.

| Path | Purpose |
| --- | --- |
| `core/domain.ts` | types, `FEEDS`, `SITES`, `MEDIA_KINDS`, `MEDIA_FORMATS`, `siteForKind` |
| `core/pipeline.ts` | collect, enrich pending keys, write, rank, reindex |
| `core/harvest.ts` | full-catalog pass for one source |
| `core/rank.ts` | materializes `popular`, `top250`, `fresh` |
| `core/normalize.ts` | dedupe key, visibility, format and image normalization |
| `core/players.ts` | translation aliases and hidden player UI parameters |
| `core/stills.ts` | episode image pipeline and source routing |
| `core/filters.ts` | feed filters used after the read |
| `adapters/http/` | app, zod schemas, routes, response envelope, image proxy |
| `adapters/libsql/` | schema, migrate, `read/*`, `write/*`, facades |
| `adapters/orama/` | search engine and R2 snapshot |
| `adapters/yani/` | anime catalog |
| `adapters/tmdb/` | movie and tv feeds, ids, genres, countries, stills, themes |
| `adapters/shikimori/` | rating lists and character art |
| `adapters/tenrai/` | fallback character art |
| `adapters/alloha/`, `adapters/collaps/` | movie and tv players |
| `adapters/vibix/` | extra players, by kp/imdb and by anime title search |
| `adapters/kodik/` | episode stills and fallback art |

## Rules

Explicit user instructions override these defaults.

- Dependencies point inward. `core` never imports `adapters`, `workers` or Cloudflare
  modules; add a port in `core/ports.ts` and implement it in an adapter.
- Parse external input with zod at the boundary: HTTP in `adapters/http/schemas.ts`,
  upstream payloads in each adapter's `schema.ts`. Derive types with `z.infer`.
- Expected failures are `Result<T, E>`. Throw only on programmer errors, wrap throwing
  code with `attempt()`. Public functions returning `Result` declare the type.
- `type`, never `interface`. `import type`. No `any`, no `!`, no `@ts-ignore`.
  `exactOptionalPropertyTypes` and `noUncheckedIndexedAccess` are on: build optional
  objects conditionally, narrow `rows[0]` before use.
- One file, one responsibility, target ~200 lines. Keep the `read/*` and `write/*` splits.
  Barrels are only the facades: `libsql/catalog.ts`, `media.ts`, `readers.ts`,
  `writers.ts`, wired by `store.ts`.
- No comments unless they explain a hidden invariant. Reasoning goes in the reply.
- No secrets, tokens or private URLs in code, tests, fixtures or docs. Configuration
  comes from `.dev.vars` (wrangler) and `.env` (node); both stay gitignored. Never print
  a secret value. The API needs `TURSO_DATABASE_URL` and `TURSO_AUTH_TOKEN`;
  `ADMIN_TOKEN` guards manual stages.
- Edit files with the editor tools, never python/sed/heredoc rewrites.
- Never commit `catalog.db`, `.wrangler/` or generated output.
- Commit only when asked. Subject line only.

## Data

- `media` holds one row per title. Responses expose `public_id` as `id`; the internal
  `key` only dedupes and never leaks.
- External ids live in `media_external`: `yani`, `shikimori`, `mal`, `kp`, `imdb`,
  `tmdb`. AniList is not used.
- Ratings in `media_rating`, players in `media_source`, characters in `media_character`,
  franchise in `franchise`/`franchise_entry`, signals in `media_signal`, feeds in
  `media_feed`, stills in `media_episode_image`.
- Dedupe prefers yani → shikimori → kp → imdb → tmdb and falls back to a normalized
  `title_year_slug` key only when no id exists (`canonicalKey`). Enrichment matches by
  ids, except the Vibix anime search, which is title-based because anime often has no
  kp/imdb.
- Visible means a poster plus one player with a non-empty translation and an `https://`
  URL (`isVisible`); `anons` titles are visible without a player. Characters without an
  image are dropped.
- Adapters cap player lists at 300 and character lists at 100.
- Formats are `TV|MOVIE|ONA|OVA|SPECIAL|SHORT_TV|SHORT_MOVIE`. Format never hides a
  title; only a missing poster or player does.
- Feeds are materialized during ingest: `popular` from decayed signals, `top250` from a
  Bayesian rating (prior 25 000, minimum 1 000 votes), `fresh` by the date a player
  appeared.
- `media_episode_image` is keyed `(media_id, season, episode)`. `season = 0` means "no
  season information", valid as a fallback everywhere and losing to a real season.
- Episode ranges `addedFrom`/`addedTo` count only `added_at > 0`. Vibix writes
  `added_at = 0` and never widens a range.
- Player URLs are rewritten in `core/players.ts`: canonical translations, Kodik
  `translations=false, only_season=true, only_episode=true`, Alloha
  `hidden=season,episode,translation`. New rewrites go there, not at call sites.
- Writes are idempotent upserts; rerunning a stage must not duplicate rows.
- Migrations are additive and idempotent: check `PRAGMA table_info` before altering and
  rebuild a table in one batch when its primary key changes.

## Sources

| Source | Used for |
| --- | --- |
| YummyTV (`YANI_API_URL`) | full anime catalog: Russian titles, ratings, players, dates |
| `shikimori.rip` | rating lists and rankings |
| `shikimori.one` | character roles with real artwork |
| Tenrai | fallback character artwork |
| TMDB | movie and tv feeds, ids, genres, countries, backdrops, season stills, themes |
| Alloha | movie and tv players and voiceovers |
| Collapse | extra movie and tv players |
| Vibix | extra players, kp/imdb match and anime title search |
| Kodik | episode stills, fallback artwork |

## Ingest

Cron or `POST /?stage=<stage>` with the `x-admin-token` header. No token answers 401,
an unknown stage 400, a failed stage 502 with `{ success: false, error }`.

| Stage | Cron | Work |
| --- | --- | --- |
| `pipeline` | every 15 min | collect, dedupe, enrich pending keys, write, rank, reindex |
| `feeds` | :17 hourly | re-materialize the three feeds from existing rows |
| `anime` | 03:23 | harvest the full YummyTV catalog |
| `movies` | 04:47 | harvest TMDB feeds, enrich through Alloha and Collapse |
| `collections` | 05:13 | discover thematic collections with ru/uk/en titles |
| `vibix` | manual | attach Vibix players without touching other fields |
| `stills` | manual | anime and dorama from Kodik, everything else from TMDB, Kodik fallback |

Every stage answers `{ stage, candidates, enriched, visible, feeds }`. A failing source
is logged and skipped, never aborts the others. Reindex is best-effort: a failed index
write is logged and the catalog keeps serving.

## HTTP

Envelope is always `{ success: true, data }` or `{ success: false, error }`.

- `GET /api/v1/health`
- `GET /api/v1/catalog/lists/:feed?page=&limit=&site=` with aliases `views_count -> popular`,
  `top_rating|imdb_rating -> top250`, `created_at -> fresh`
- `GET /api/v1/catalog/updates?limit=&site=`
- `GET /api/v1/catalog/facets?site=`
- `GET /api/v1/catalog/search?q=&page=&limit=&yearFrom=&yearTo=&genre=&kind=&ageRating=&status=&format=&tag=&country=&site=`
- `GET /api/v1/catalog/media/:id`
- `GET /api/v1/catalog/external/:provider/:id`, `/external/batch?provider=&ids=&titles=`
- `GET /api/v1/catalog/similar/:id`
- `GET /api/v1/catalog/collections`, `/collections/:id`, `/collections/movies`, `/collections/movies/:key`
- `GET /api/v1/catalog/schedule?days=&site=`, `days` 1–31, default 14
- `GET /image/:provider/:type[/:size]/:key`, whitelisted hosts and sizes only

`site` is `all | neoani | neowatch`; `limit` caps at 100. The feed narrows by `kind` in
SQL (anime and dorama versus movie and tv) and recounts with `COUNT(*)`, then
`core/filters.ts` drops non-Japanese genres for `neoani` in memory, so a page can be
shorter than `limit`. Lists, search, collections and schedule cache for 120 s with
`stale-while-revalidate=600` unless `CACHE_ENABLED=false`.

## Search

Orama runs inside the API worker with `@orama/stemmers/russian`, stemming the index and
the query. The snapshot is `catalog.json` in the `neowatch-search` R2 bucket, rewritten
by ingest after every pipeline pass and loaded once per isolate. A new searchable field
needs the Orama schema, the document mapping and `tests/orama.test.ts`.

## Checks

```sh
npm run typecheck
npm test
npm run lint
```

- Tests use a temp SQLite file from `tests/helpers/db.ts` and never touch Turso or the
  network; stub `fetch` for adapters. Use the exported `NOW`.
- A bug fix starts with a failing test. Routes get a case in `tests/http.test.ts`, store
  behavior in the matching suite. No sleeps, no retries, no order dependence.
- Dev servers: `npm run dev:api` and `npm run dev:ingest`.

## Traps

- `wrangler dev` needs `.dev.vars` as plain `KEY=value`; quoted tokens break it.
- The API caches its app per isolate (`app ??=`): a local schema change needs a restart.
- The image proxy silently 404s unknown hosts and sizes. A new upstream means editing
  `UPSTREAMS` in `adapters/http/image.ts` and the frontend `imageSrc` helper.
- An empty translation makes a player invisible; normalize through `core/players.ts`.
- Collection titles are stored as ru/uk/en. The `collections/movies` routes show
  `titles.ru`, and a missing Russian title stays an empty string.
- Schedule answers a padded window; the client picks its local days.
