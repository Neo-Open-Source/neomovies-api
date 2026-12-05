import { createStore } from '../adapters/pg/store';
import { createTmdbArt } from '../adapters/tmdb/art';
import { runArt } from '../core/art';
import { openSql } from './db';
import { loadEnvFile, optional } from './env';

// Fills missing synopses and backdrops from TMDB, and promotes a longer Alloha
// synopsis over a one-line TMDB overview already stored on the row.
//
// Usage: npm run backfill:art -- [--limit=5000] [--concurrency=8] [--id=698476,401199]

loadEnvFile();

const args = new Map(
  process.argv.slice(2).map((arg) => {
    const [key, value] = arg.replace(/^--/, '').split('=');
    return [key ?? '', value ?? '1'];
  }),
);
const limit = Number.parseInt(args.get('limit') ?? '5000', 10);
const concurrency = Number.parseInt(args.get('concurrency') ?? '8', 10);
const ids = (args.get('id') ?? '')
  .split(',')
  .map((value) => Number.parseInt(value, 10))
  .filter((value) => Number.isFinite(value) && value > 0);
const apiKey = optional('TMDB_API_KEY') ?? '';

if (apiKey === '') {
  console.error(JSON.stringify({ error: 'TMDB_API_KEY is required' }));
  process.exit(1);
}

const sql = openSql();

const store = createStore(sql);
const startedAt = Date.now();

const result = await runArt({
  store,
  source: createTmdbArt({ apiKey }),
  logger: (event) => console.log(JSON.stringify(event)),
  config: { limit, concurrency, ids },
});

if (!result.ok) {
  console.error(JSON.stringify({ error: result.error }));
  process.exit(1);
}

const report = result.value;
console.log(
  JSON.stringify({
    titles: report.titles,
    fetched: report.fetched,
    described: report.described,
    bannered: report.bannered,
    meta: report.meta,
    failed: report.failures.length,
    seconds: Math.round((Date.now() - startedAt) / 100) / 10,
  }),
);
