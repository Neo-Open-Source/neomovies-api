import { createKodikStills } from '../adapters/kodik/stills';
import { createStore } from '../adapters/pg/store';
import { createTmdbStills } from '../adapters/tmdb/stills';
import { routeStills, runStills } from '../core/stills';
import { openSql } from './db';
import { loadEnvFile, optional } from './env';

// Fills episode frames for titles by internal id, or for the oldest titles
// without frames when no ids are given. TMDB handles series and films, Kodik
// handles anime and is the fallback source.
//
// Usage: npm run backfill:stills -- [--limit=5000] [--id=98341,12345]

loadEnvFile();

const args = new Map(
  process.argv.slice(2).map((arg) => {
    const [key, value] = arg.replace(/^--/, '').split('=');
    return [key ?? '', value ?? '1'];
  }),
);
const limit = Number.parseInt(args.get('limit') ?? '5000', 10);
const ids = (args.get('id') ?? '')
  .split(',')
  .map((value) => Number.parseInt(value, 10))
  .filter((value) => Number.isFinite(value) && value > 0);

const sql = openSql();
const store = createStore(sql);

const kodik = createKodikStills({
  apiUrl: optional('KODIK_API_URL') ?? 'https://kodik-api.com',
  token: optional('KODIK_TOKEN') ?? '',
});
const tmdb = createTmdbStills({ apiKey: optional('TMDB_API_KEY') ?? '' });

const started = Date.now();
const result = await runStills({
  store,
  source: routeStills(kodik, tmdb, kodik),
  logger: (event) => console.log(JSON.stringify(event)),
  config: { limit, concurrency: 4, ids },
});

if (!result.ok) {
  console.error(JSON.stringify({ error: result.error }));
  process.exit(1);
}
console.log(
  JSON.stringify({
    media: result.value.media,
    updated: result.value.updated,
    images: result.value.images,
    failed: result.value.failures.length,
    seconds: Math.round((Date.now() - started) / 100) / 10,
  }),
);
