# NeoWatch API (Go) — agent rules

Go rewrite of the `neomovies-api` v1 REST API. Contract stays v1 — no v4. GraphQL is an additive read-only slice on the same services.
Current scope: content core, live player parsers (Kodik, Alloha) for `browse` (recent),
metadata-first `search` with availability resolution, and precomputed `popular`/`top` feed pages.
Reference implementation is read-only: `/Users/emily/Projects/neomovies-api`.

## Search modes

`GET /api/v1/catalog/search` is **indexed** and must stay in the low tens of milliseconds:

```
cmd/index  reads precomputed pages → search_docs + search_terms (Turso)
GET /search?q=…  → memory cache 60 s → Turso token index (no network, no providers)
GET /search?deep=1  → live federation (TMDB/KP/Shikimori/AniList/Kodik + availability)
```

- Typeahead and the default client path use the index. `deep=1` exists for the results page when
  the index has no answer; it costs 3–4 s and must never be the default.
- Ranking: all query tokens must match (`AND`, last token is a prefix match), otherwise the query
  relaxes to `OR` ranked by hits then votes. Terms are normalized (`ё→е`, lowercase, ≥2 chars).
- The index covers what the feed pages already contain (~8 000 titles at 50 pages × 8 lists).
  If a query returns nothing, the client may retry with `deep=1`; do not silently federate.
- Shikimori hides part of its catalog (LGBTQ+ titles are often restricted), so AniList rankings
  are crawled into the index independently of the feeds:
  `neowatch-index -anilist 40 -anilist-list popular|top` (50 titles per page). One scheduled run
  per list; a title hidden on Shikimori becomes searchable without `deep=1` as soon as its
  AniList popularity rank is crawled. AniList candidates resolve through Kodik by `idMal`
  (`shikimori_id` = MAL id, validated by year/aliases), so the stored key/dedicated title matches
  the Shikimori-sourced docs.
- Unauthenticated AniList allows 30 requests/min (`x-ratelimit-limit: 30`); the crawl paces pages
  at 2.1 s (`aniListInterval`) and a run is ~40 requests per list. MAL itself needs a registered
  client id (`api.myanimelist.net` answers 403) and its ranking carries no Russian titles; AniList
  already exposes `idMal`, so it covers MAL. Do not add Jikan: it is an unofficial third party and
  was unreachable (30 s timeout) during planning.
- `search_docs.terms` keeps each title's token order and repeats shared words instead of one
  global dedupe: the phrase check for 3+ tokens must find an alias as a contiguous run
  ("sasayaku you ni koi wo utau" survives even when "wo" was dropped from the Kodik original).
- A rebuild from pages preserves existing terms (`DocsByKeys`), because pages do not serialize
  `Card.Aliases` (`json:"-"`); without it a reindex would silently drop English/romaji aliases.
- Reindex after every cron page build (`cmd/index`); it reads pages, dedupes by key and prefers the
  `available: true` document. Never query providers during indexing.
- Public search results must have a poster; sparse metadata cards are never returned and never
  written to the index (`indexableCard` also requires available or rating > 0). `cmd/index -prune`
  deletes posterless documents from `search_docs` + `search_fts`.
- The phrase check for 3+ tokens runs against `search_docs.terms` (all aliases), not only the
  Russian title, so "Bloom into you" finds "В конечном счёте я стану твоей".
- Ranking is FTS5 (`search_fts`, unicode61 + diacritics), not the old `search_terms` + LIKE scan:
  `search_terms` is dropped, `search_docs.terms` keeps the tokenized aliases, and the query is
  `MATCH` with the last token as a prefix. Order: exact/prefix title tier, `bm25`, `votes DESC`,
  `available DESC`. A query with three or more tokens must also contain the full phrase in the
  title or aliases. There is no OR fallback:
  morphology/synonyms are a separate concern, not a reason to return token soup.
- Turso bills a round trip per statement: FTS writes are batched (one `DELETE … IN`, one multi-row
  `INSERT INTO search_docs`, one multi-row `INSERT INTO search_fts`).
- Measured: 3 905 docs (304 pages) index in ~19 s; a cold indexed query is 50–70 ms, a repeat is
  ~1 ms from memory. `deep=1` stays at 3–4 s.
- Turso bills a round trip per statement. Index writes must be batched: one `DELETE … IN (…)`, one
  multi-row upsert, terms in chunks of 300. Statement-per-document times out at 10 minutes.

## API surface: routes, OpenAPI, GraphQL

- Every route is registered in chi (`internal/api/handler.go`, `users.go`) **and** in the operation
  registry `internal/api/openapi_routes.go` (method, path, params, request body, response type).
  Adding, changing or deleting a route without updating the registry is a bug:
  `TestRoutesAndOpenAPIAgree` walks the real chi router and fails both on a route without an
  operation and on an operation without a route.
- `GET /openapi.json` is generated at runtime by `kin-openapi` + `openapi3gen` reflection over the
  response structs (never a hand-written JSON). Component names are package-qualified
  (`media.Season` vs `playback.Season`); `ResolveRefsIn` fills refs before serving.
- `GET /api/v1/image?url=…` streams poster/profile images from allowlisted media CDNs
  (`image.tmdb.org`, Kinopoisk/Yandex, Shikimori, MyDramaList, OpenMovieDB) with immutable edge
  caching. It is the only allowed way for clients to load third-party images; arbitrary hosts are
  rejected to keep it from becoming an SSRF/open proxy.
- `POST /api/v1/graphql` (graph-gophers/graphql-go with `UseFieldResolvers`) exposes search, lists,
  media + credits, person + filmography, similar/recommendations/related cast/studio, season/episode,
  playback, calendar and collections over the same services. Schema:
  `internal/graphql/schema.gql`; GraphQL types and mappings: `internal/graphql/types.go`,
  `convert.go`. Schema/struct-tag drift fails `ParseSchema` at startup, so keep them in sync.
- Watch-later is not needed and must not be added.

## Turso cost rules

- `search_fts.key` is UNINDEXED: `DELETE FROM search_fts WHERE key IN (…)` scans the whole virtual
  table — measured **17 851 row reads per batch** at 15k docs. FTS rows are therefore deleted by
  `rowid`, which equals `search_docs.rowid`: upsert docs first, read `key,rowid`, then delete and
  insert by rowid (`internal/store/search_index.go`). A one-time `meta('fts_rowids')` migration
  rebuilds the table with aligned rowids.
- Never `SELECT COUNT(*)` just to test emptiness — it scans everything; `SELECT 1 … LIMIT 1` reads
  0 rows.
- `availability.version` guards the verdict payload shape: bump `verdictVersion` in `catalog` when
  the stored payload changes. Stale versions are re-resolved instead of trusted; an old payload
  without `playable` once flipped the whole anime feed to `available:false`.
- Measured with Turso `rows_read`: key-based FTS delete 17 851 → rowid delete 0–1 per batch.

## Live search pipeline (deep=1)

```
query ─┬─ TMDB (multi/movie/tv, ru-RU)  ─┐
       ├─ Kinopoisk (unofficial API)     ─┤
       ├─ Shikimori (anime, ru titles)   ─┼─ merge by ids, then title+year ─ rank ─ availability
       ├─ AniList (anime, idMal)         ─┤                                      │
       └─ Kodik title search             ─┘                    Alloha (kp→imdb→tmdb)
                                                                Kodik  (kp→imdb→shikimori)
```

- Alloha has **no text search**: its catalog only answers by id (`kp`/`imdb`/`tmdb`) and by list
  pages. It contributes availability, never candidates.
- Kodik is a real source because it holds titles TMDB/KP miss. Its `title=` search is fuzzy, so a
  hit is accepted only when: poster exists, `candidateMatchesTokens` passes, and the item has
  rating > 0 or `status = anons`. "The Hobbit" → "Коробка" must never reach a client.
- A card is `available: true` only when a payload is playable: any Alloha item, or a Kodik item
  with `link` (KodikSnapshot.playable). `anons`/not-yet-released items stay in results with
  `available: false` and `status: "anons"` — that is the "coming soon" state.
- AniList-sourced candidates keep `anilistId`, `malId`, `anilistRating` (score/10) and
  `anilistVotes` (popularity) on the card; they are written to pages/search docs and exposed in
  GraphQL. MAL has no separate score: AniList only exposes `idMal`, and MAL's own score needs an
  OAuth client (Jikan is unreliable), so `malId` is stored without a MAL rating.
- Anime availability checks **both** providers in this order: Shikimori search → Kodik by
  `shikimori_id`. AniList-sourced candidates already have `idMal`, so they try Kodik by that id
  first and only then fall back to a Shikimori title search. If Shikimori hides the entry
  (LGBTQ+ titles are often restricted), the AniList `idMal` is used as the Kodik `shikimori_id`
  — Shikimori ids usually equal MAL ids — and the result is validated by year or alias
  intersection before accepting it. If that fails, match TMDB by title+year (undated results are
  rejected) and resolve through `external_ids`. Kodik's `kp`/`imdb` are then used to ask Alloha.
  Never stop at Kodik alone.
- Same word ≠ same title: "Mono" the anime and "Mono" the 2024 movie are separate docs; only the
  exact work (ids/year) gets its availability verdict.
- Indexed results are ordered playable-first, then exact/prefix title, then hits/votes.

- Metadata sources find titles; providers only answer "can we play it".
- No local mirror, no local popularity/top lists: the catalog is not stored, every search fans
  out live and caches only the response (5 min) and the availability verdict (10 min).
- One failing source must not fail the search: results are partial, the failure is logged with
  `source` and a redacted URL. Search returns 502 only when **every** metadata source failed.
- An item missing from both providers is still returned, with `"available": false`, so clients
  can render a "coming soon" state. Never drop metadata just because providers lack it.
- TMDb-only candidates (no kp/imdb yet) resolve Alloha first, then reuse the ids Alloha returned
  to ask Kodik. Do not skip that second hop.
- MyDramaList has no public API: its ratings/tags come from Kodik `material_data`
  (`mydramalist_*`), never from a scraper.

## Feed pages (popular / top)

Never fan out in the request path. Feed pages are precomputed JSON:

```
cmd/cron  →  TMDB trending week (tv popular), TMDB popular/top (movie) + top (tv),
             TMDB discover KR (dorama), Shikimori ranked (anime)
          →  availability (Alloha/Kodik)
          →  Turso pages(id, payload, generated_at)
GET /api/v1/catalog/lists/{kind}/{list}?page=N
          →  Upstash Redis (2 min TTL)  →  Turso  →  empty page
```

- Page id is `{kind}:{list}:{page}`; the payload already contains `kind, list, page, totalPages,
  totalResults, generatedAt, items`, so the handler returns it verbatim inside the v1 envelope.
- `buildOrderedCards` keeps the source ranking; `search` alone reorders available-first.
- TV popular is TMDB's weekly trending list (not `/tv/popular`, which is an all-time engagement
  ranking dominated by old shows); talk/reality/news/soap entries are dropped.
- Feed pages exclude unreleased titles: candidates with a future release/first-air date or
  `status: anons` never reach `popular`/`top`. GraphQL `Card.releaseDate` exposes the exact date.
- An unbuilt page is a 200 with `items: []` and `totalPages: 0`, so clients stop scrolling.
- Cron writes Turso only; Redis is filled by the read-through on first hit (cache-aside, TTL 2 min).
  Never write pages straight to Redis: a restart must not empty the feed.
- Depth is flags: `neowatch-cron -from 1 -to 15 -depth 50`, optionally narrowed with
  `-kind anime -list popular`. One run must fit 900 s: at ~6 s/page for 8 lists, a shard is
  ~15 pages per list. 50 pages × 20 titles per list, ~2.5 MB in Turso.
- `availability` table persists verdicts for 24 h (`found`/`missing`); re-runs reuse them instead
  of calling Alloha/Kodik again. Never store `error` verdicts — a throttled provider must not
  turn into a permanent "unavailable".
- No fans-out in the request path: memory (60 s) → Upstash (2 min) → Turso → empty page.

## Layout (keep files under ~250 lines)

```
main.go     Appwrite Go runtime entrypoint (package handler, Main)
cmd/server  HTTP API          cmd/cron  feed pages + search docs
cmd/index   rebuild index     cmd/crawl Kodik catalog → index
internal/api        transport only (envelope, params, status, headers)
internal/catalog    search.go (index) · search_live.go (deep) · availability.go
                    metadata.go (candidates/merge) · cards.go (cards, dedupe)
                    browse.go · lists.go · normalize.go · merge.go · keys.go
internal/playback   types/url/match/builder/alloha/kodik/service
internal/store      store.go (pages) · verdicts.go · search_index.go
internal/provider/  one file per provider (wire format only)
internal/pages      memory → Upstash → Turso read-through
```

Rules that follow from this layout: `internal/api` never talks to providers; `catalog` never parses
provider JSON; `playback` owns iframe URL assembly; `store` owns SQL only.

## Stack

| Category | Choice |
|---|---|
| Language | Go 1.26 (from nixpkgs `go`, only inside the flake shell) |
| HTTP | `net/http` + chi v5, `go-chi/cors` |
| Outbound | `hashicorp/go-retryablehttp` behind `internal/platform/httpx` |
| Concurrency | `golang.org/x/sync/errgroup` |
| Env | `joho/godotenv` + `internal/config` |
| Providers | TMDB, Kinopoisk (unofficial), Shikimori, AniList, Alloha, Kodik |
| Pages | Turso (libSQL) durable + Upstash Redis (REST) read-through cache |
| Deploy target | Appwrite Cloud Functions (`go-1.26`); Turso replaces Neon/ent entirely |
| Tests | `go test ./...` — internals next to the package, black-box HTTP in `tests/` |

## Verify before reporting done

```
nix develop path:$PWD -c sh -c 'gofmt -l -w . && go vet ./... && go test ./...'
nix develop path:$PWD -c sh -c 'go build -o /tmp/neowatch-server ./cmd/server && PORT=3210 /tmp/neowatch-server'
curl -sG localhost:3210/api/v1/catalog/search --data-urlencode "q=Наруто" | jq '{n: (.data.items|length), available: [.data.items[]|select(.available)]|length}'
```

- Always encode query params (`--data-urlencode`); a raw space in the URL makes `curl` fail
  silently and the previous response stays in the output file.
- `gofmt -l -w .` is not optional. No linter is configured yet.
- Kill the server by port (`lsof -ti tcp:3210 | xargs kill`): `go run` leaves the compiled child
  alive and the next run silently talks to the stale binary.

## Environment notes

- Go is **not** installed globally; `brew go` would build from source on this Intel Mac. Use the flake.
- `nix develop` reads the committed tree. This repo is a dirty git tree, so always use
  `nix develop path:$PWD` (absolute path). Lix 2.94 has no `--no-clean`.
- Secrets live in `.env` (gitignored). `.env.example` lists the keys. Never print token values in
  output, logs, or diffs; `httpx.Redact` exists for URLs.
- Kinopoisk here is the **unofficial** API `kinopoiskapiunofficial.tech` with `X-API-KEY`;
  `api.poiskkino.dev` is a different service and rejects this token.
- Turso and Upstash must live in the same region as the Appwrite function (EU/Frankfurt). The Redis
  client talks to the Upstash **REST** endpoint (`UPSTASH_REDIS_REST_URL/TOKEN`), not the TCP URL:
  serverless functions must not pay a TLS+AUTH handshake per invocation.
- `REDIS_URL`/`TURSO_*` are read by both `cmd/server` and `cmd/cron`; `cmd/cron` needs Turso only.

## Code rules

1. Delete unused code immediately: params, constants, struct fields, provider fields, imports.
   No "just in case", no commented-out code, no archives.
2. No speculative abstraction: an interface, wrapper, generic or seam appears only with 2+ real
   call sites (`ttlCache` has three, `convert` has two).
3. No do-nothing wrappers — neither a function that only forwards, nor a file holding one const.
4. No flag-params switching behavior inside a function; split into distinct functions.
5. Validate at boundaries only: `internal/api` parses and rejects query params, services and
   providers assume valid input and do not re-check.
6. No silent error swallowing. Provider errors either reach the handler (browse) or are counted
   and logged per source (search aggregation); an all-failed search is a 502.
7. Numbers that arrive as JSON numbers *or* strings go through `jsonx.Number`; never scatter
   per-field string-to-number hacks.
8. Prefer a maintained library over hand-rolled code when it removes real code (router, CORS,
   retries, errgroup, dotenv) and stdlib (`slices`, `maps`, `cmp`) when it is enough. A new
   dependency must delete more lines than it adds.
9. One responsibility per file; split past ~200 lines; keep boundaries:
   `internal/provider/*` = wire format, `internal/catalog` = normalization/merge/dedupe/rank,
   `internal/api` = transport (envelope, headers, status mapping), `internal/platform` = infra.
10. Naming follows Go idiom, with one suffix idiom per role: `…Client` (provider), `…Service`,
    `…Page`, `…Params`, `…Payload`, `…Card`, `…Record`, `…candidate` (internal metadata row).
11. Comments: zero by default. One line only for a hidden invariant or a workaround naming an
    external bug. Never restate what the code does.
12. TODO needs a tracker link, otherwise it gets fixed in the same change.
13. No feature flags or config knobs nobody toggles. Env carries tokens, base URLs and port only;
    sizes, timeouts and TTLs are package constants.

## v1 contract invariants

- Envelope: `{"success":true,"data":…}` and `{"success":false,"error":"…"}`.
- Catalog keys are canonical, not arrival-order dependent (`MergeProvider` ends with
  `canonicalKey`): anime with a Shikimori id → `shikimori_<id>`, else `kp_<id>` → `imdb_<id>` →
  `tmdb_<id>` → provider key (`kodik_`, `alloha_`). Metadata-only rows may use `anilist_` / `mal_`.
- Browse cursor is `base64url(JSON({"a":<allohaPage>,"k":<kodikNext|null>})))` — old client cursors
  must keep decoding.
- Public feeds emit only cards with a poster, a rating > 0 and a playable provider; feed pages drop
  cards that cannot be opened in the player. Alloha and kodik cards interleave position-by-position,
  alloha first.
- Cache headers per endpoint are part of the contract: browse
  `public, max-age=120, stale-while-revalidate=600`, search/health
  `public, s-maxage=300, stale-while-revalidate=600`.
- `search` reports `totalPages` as `1` when it has items: sources are heterogeneous, so a real
  page count would be invented. `page` is passed through to every metadata source.

## Metadata language

Russian only. There is no `language` query param, no `localized` map, no per-language title
fallback and no international poster field. Do not reintroduce them.

## Known limitations

- Kinopoisk free tier is rate limited (~5 rps / daily quota); it is one of four sources, so its
  failure degrades results but never breaks the endpoint.
- Availability is two provider calls per candidate, capped at 4 in flight. A cold search of 20
  candidates takes ~2–4 s; the availability cache (10 min) and response cache (5 min) keep
  repeats at milliseconds.
- MyDramaList search does not exist; doramas are found through TMDB/Kinopoisk and Korean origin.
- Alloha returns **503 under parallel load**. It is throttled to 2 concurrent requests in the
  client, and TMDB-only candidates first resolve `external_ids` (imdb) so Kodik answers in
  parallel. Alloha's `tmdb=` selector is the last resort: it 503s most often.
- Feed pages are served from a 60 s process cache (≈1 ms), then Upstash (≈50 ms), then Turso.

## Known inherited bugs that were fixed here

- Genre aliases keyed with `ё` were unreachable in TypeScript because aliases are matched *after*
  `ё→е` normalization. Go map keys are stored in normalized form.
- `сенён` was a typo of `сёнэн` and collided with `сенен` (seinen) after normalization; it is dropped.
- `sharesIdentity` must not treat two empty IMDB ids as a match, or every candidate collapses into one.

## Playback (`GET /api/v1/player/media`)

- Query: `kp`, `tmdb`, `imdb`, `shikimori`, `type=movie|tv`, `hideUi` (default **true**).
- Ported from `modules/playback`: Alloha `translation_iframe`/`seasons/episodes` and Kodik
  `playlist` (POST `/search` with `with_seasons`+`with_episodes`), grouped into
  season → episode → translation → quality → provider(iframe), sorted and URL-deduped.
- `hideUi` adds `hidden=season,episode,translation` for Alloha and
  `translations=false&only_season=true&only_episode=true` for Kodik; `start`/`autoplay` are
  supported by the URL helpers and tested.
- Anime prefers Kodik sources first, everything else Alloha first; the builder dedupes by URL.
- Response: `{kind, ids:{kpId,imdbId,tmdbId,shikimoriId}, seasons:[{season,episodes:[…]}]}`.
- Never proxy video: players stay external iframes; Cache-Control is short (60 s).

## Media details (`/api/v1/media/{type}/{id}`)

- `internal/media` maps TMDB detail + credits into the v1 shape: `mediaType, tmdbId, title,
  originalTitle, overview, poster/backdrop (w500/w1280), releaseDate, genres, voteAverage,
  voteCount, popularity, runtime | numberOfSeasons/numberOfEpisodes/seasons, status, tagline,
  imdbId, kpId, available, providers, catalogKey, logo/logos`.
- Logos come from TMDB `/images` (`include_image_language=ru,en,null`), sorted ru → en → textless,
  capped at 3, rendered at w500. Detail requests are memoized for 60 s, credits for 10 min.
- `charactersByKey(key)` is Shikimori-only (anime): `/animes/{shikimoriId}/roles`, mapped to
  `{id, name, nameRussian, image, role (Главный/Второстепенный), seiyuu}`, main roles first, cached
  for 30 min. The client favorites API already accepts `type=character`, so characters are
  favoritable with a snapshot (`title`, `image`, `subtitle`). Non-anime titles return `[]` — TMDB
  has no character entities.
- Availability comes from `catalog.CheckAvailability` (the same verdict cache), so a detail request
  costs at most one TMDB call plus cached provider verdicts.
- `/credits` returns `{cast, crew}` with profile URLs (w185); it never touches providers.
- `/recommendations` and `/similar` are TMDB pages enriched through the index by `tmdb_id`
  (`store.DocsByTMDB`), one Turso query per page, no provider calls. `available` is `true/false`
  when the title is known to the index and **`null` when unknown** — never invent "coming soon".
  Playable items are sorted first.
- `/related/studio` discovers titles from the same company (movie) or network (tv), excluding the
  source id and returning `label` with the studio name; `/related/cast` scores titles shared by the
  top 5 cast and up to 8 creators, sorted by shared credits then popularity. Both accept `resolve=1`.
- `/season/{n}` and `/season/{n}/episode/{e}` are TMDB-only (tv), stills at w300.
- Responses use the shared edge cache headers (5 min).
- Do not invent fields the TS mapper does not emit; extend `internal/media` and AGENTS together.

## Genres, tags and people

- Genres and tags are **not** separate routes: they are filters on `/catalog/search` and
  `/catalog/lists/{kind}/{list}` (`?genre=`, `?tag=`) and reusable service functions
  (`catalog.Discover`, `Card.HasGenre/HasTag`).
- `q` may be empty when `genre` or `tag` is given; that switches the request to live TMDB discover
  (`catalog.Discover`) with real availability resolution. Results are cached 5 minutes.
- Genre names are matched through `CanonicalGenre` (Russian and English aliases). TMDB keeps
  Romance/Soap out of the tv genre list, so `genreID` falls back to the movie dictionary before
  returning empty. Tags map to TMDB keywords via `/search/keyword` (cached 24 h, misses cached as 0).
- For anime the discover request forces `with_genres=16&with_origin_country=JP`; for dorama
  `with_origin_country=KR`; the requested kind always wins because TMDB discover rows carry no
  `media_type`.
- `?studio=` works the same way: anime answers from the Shikimori studio dictionary
  (`/api/studios`, 1 936 entries cached 24 h, exact name then `real`-studio substring match) through
  `/api/animes?studio=…`; movie/TV/dorama map the name to a TMDB company (`/search/company`,
  cached 24 h) and use `with_companies` or `with_networks` (a zero-result network query retries as a
  company). This covers anime studios (MAPPA, ufotable) as well as TMDB companies.
- With a query, `genre`/`tag`/`studio` filter the indexed cards by `Card.Genres`/`Card.Tags`/`Card.Studios`.
- Card genres/tags are always canonicalized and sorted (`NormalizedGenres`) before they reach pages,
  search docs or GraphQL, so the same work exposes the same array regardless of provider merge
  order. Alias lookup also retries with `-`/`_` replaced by spaces, so Kodik's
  `удостоено-наград` → `award-winning`. Add new Russian aliases to `genreAliases` instead of
  leaving mixed-language arrays.
- `/api/v1/person/{id}` and `/api/v1/person/{id}/credits` come from TMDB
  `append_to_response=combined_credits`: credits are deduped by `mediaType:id`, cast wins over a
  crew row for the same title, sorted by popularity and paginated (20 per page, max 50).

## Calendar (`/api/v1/calendar`, `/calendar/{kind}`)

- Anime comes from the Kodik dump (`KODIK_CALENDAR_URL`, next episode + aired/total), cached 10 min.
- Movies come from TMDB `discover` bounded by `primary_release_date.gte/lte`.
- TV comes from TMDB `discover` with `air_date.gte/lte`, then `/tv/{id}.next_episode_to_air`
  gives the real season/episode/date (20 calls, cached 10 min per window).
- Availability is attached from the index (`DocsByKeys` for `shikimori_*`, `DocsByTMDB` otherwise);
  unknown stays `false` here because the calendar only lists already announced events.
- Dorama calendar is TMDB Korea: one `first_air_date` window pass (premieres) plus `with_status=0`
  returning-series pages 1-2 with `next_episode_to_air`. `air_date.gte/lte` is wrong for TV
  discover — it returns old premieres and only 113 rows; `first_air_date.*` is the working filter.
  The window filter then keeps only events inside `from..to`.
- Response: `{source, generatedAt, items, page, totalPages, totalResults}`; window defaults to
  today..+14 days, limit 200.
- Kodik anime entries win ties: same-day events sort Kodik first, then by time, and duplicate
  title+day rows collapse to one. TMDB rows are cleaned (`tmdbJunk`): no poster, non-Cyrillic/Latin
  title, or news/reality/soap/talk genre ids are dropped.
- `airsAt` is a full RFC3339 timestamp only when a real air time exists (Kodik); TMDB episodes and
  movies are date-only (`YYYY-MM-DD`) because TMDB has no broadcast time. Never fabricate `00:00`.
- Calendar items are resolved against the search index before pagination and rows without a
  `catalogKey` are dropped: every event must open a detail page, so TMDB-only noise never reaches
  the client.
- Season/episode are exposed for TMDB premieres (1/1) and next episodes; Kodik exposes episode
  number only (the dump has no season).

## Accounts, tracking, posts

- PKCE login against Neo ID is used **once**, on the first sign-in. The account then belongs to
  NeoWatch: internal UUID, our HS256 JWT (15 min) and opaque refresh token (SHA-256 hash in Turso,
  30 days, rotated on refresh). Subsequent logins find the account by Neo ID `sub`.
- Profile fields: `username` (3-24, a-z0-9_), `displayName`, `bio`, `avatar`, `banner`.
- Assets go straight to R2: `POST /me/avatar/upload-url` / `/me/banner/upload-url` with
  `{contentType}` return `{uploadUrl, publicUrl, key, expiresIn}`; the client PUTs the bytes to
  `uploadUrl` and then `PATCH /me` with `publicUrl`. Only `image/jpeg|png|webp`; PUT presign cannot
  cap the size, so the client enforces the limit. Without `R2_*` env the endpoints answer 503 and
  the rest of the API keeps working.
- A user has exactly one avatar and one banner. On `PATCH /me` the previous asset is deleted from R2
  after the update succeeds, but only when its URL belongs to our public base **and** its key is
  under `avatars/<userID>/` or `banners/<userID>/`. External URLs are never deleted. Delete is
  best-effort: a failure is logged and does not fail the profile update. `R2_ENDPOINT` overrides the
  S3 endpoint (tests use a local fake).
- Entries: `watching|completed|planned|paused|dropped`, score 0..10 (0 clears), progress, total,
  start/finish dates, rewatches, notes, private. The entry stores a snapshot (title/poster/genres/
  kind/duration) enriched from the search index by key, so stats never need a join.
- Stats: per-kind counts, episodes (sum progress), days (progress × duration / 1440), mean score.
  Genre overview counts entry genres. Private entries are hidden from other viewers everywhere.
- Favorites are a separate entity, AniList-style: `media`, `character`, `staff`. Each row stores a
  snapshot (`title`, `image`, `subtitle`) because TMDB has no character entity — the client sends
  the character/staff card from credits. Endpoints: `GET /me/favorites?type=`,
  `PUT|DELETE /me/favorites/{type}/{id}`, `GET /users/{username}/favorites?type=`. Profile returns
  per-type counts. `PUT /me/entries/{key}` also accepts `favorite`, which syncs the media favorite
  row; `EntryView.favorite` reflects it.
- Posts: text and/or an `imageUrl` (http/https only, never uploaded to our storage). No likes or
  comments yet. Activity = posts + entry updates merged by timestamp.
- Without `NEO_ID_CLIENT_ID/SECRET/REDIRECT_URI` + `JWT_SECRET` the auth endpoints answer 503
  "Authorization is not configured"; the rest of the API keeps working.

## Appwrite deployment

- The Go module is **`openruntimes/handler`** on purpose: Appwrite's Go runtime replaces that module
  path with the uploaded function directory. Do not rename it; all internal imports are
  `openruntimes/handler/internal/...`.
- Root `main.go` is `package handler` with `Main(openruntimes.Context)`. It initializes the whole
  API once per warm container (`sync.Once`) and forwards `Context.Req.Raw` (the real `*http.Request`,
  body rewound) to the chi handler, returning status/headers/body through `Context.Res.Binary`.
- `GET /` returns the same health payload as `/api/v1/health`; both are `no-store`.
- `appwrite.config.json` (CLI v28+) describes one function: `neowatch-api`, runtime `go-1.26`,
  entrypoint `main.go`, path `./`, timeout 60. `projectId` is a public identifier, safe to commit;
  secrets stay in Appwrite environment variables, never in the repo. `.env` is in `ignore`.
- Manual deploy: `appwrite login`, then `appwrite push function` from the repo root.
- Automatic deploy: in Console → Function → Settings → Configuration → Git settings, connect the
  GitHub repository, set the production branch (e.g. `main`), root directory `./`, entrypoint
  `main.go`. Every push to the production branch builds and activates a deployment; pushes to other
  branches create inactive deployments. `appwrite.config.json` is not used by Git deployments.
- Set every key from `.env.example` as function environment variables in the Console (Neo ID values
  are already in the local `.env`); `.env` is gitignored, so Git deployments never see it.
- Give the function a domain (Console → Function → Domains); requests are then
  `https://<domain>/api/v1/...`, health at `/`. Cron/crawl/index/anilist still run as separate
  scheduled jobs — Appwrite scheduling for them is not wired yet.

## Production notes

- `cmd/server` has `ReadHeaderTimeout` 10 s, `ReadTimeout` 30 s, `WriteTimeout` 60 s, idle 60 s and
  graceful shutdown. Redis is optional: without Upstash the API logs a warning and reads pages from
  memory + Turso. Health answers `no-store`.
- Feed pages stay in Turso, so a cache restart never empties the feed.

## Roadmap

1. Deploy: Appwrite Cloud `go-1.26` function + domains; cron/crawl/index/anilist as scheduled
   functions.
2. Categories are intentionally **not** a domain: `popular/top` feed keys, genre/tag/studio
  filters and editorial `/collections` cover the v1 use cases.
4. Deploy: Appwrite Cloud `go-1.26` function + domains; cron/crawl/index as scheduled functions.
5. Add `NEO_ID_*` and `R2_*` credentials to `.env` to enable sign-in and uploads.
