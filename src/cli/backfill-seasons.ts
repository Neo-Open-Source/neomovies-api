import { createAllohaSeasons } from '../adapters/alloha/seasons';
import { localSql } from '../adapters/libsql/client';
import { createStore } from '../adapters/libsql/store';
import { runSeasons } from '../core/seasons';
import { loadEnvFile, optional } from './env';

// Fetches the full season and episode list from each Alloha player page. The
// Alloha list API caps a title at 300 players, so long shows arrive truncated
// and would otherwise keep the provider selectors visible on the watch page.
//
// Usage: npm run backfill:seasons -- [--limit=100000] [--concurrency=6] [--refresh]

// --refresh skips the network and only recomputes media episode counters for
// every visible title, e.g. after a bulk player write.

loadEnvFile();

const args = new Map(
  process.argv.slice(2).map((arg) => {
    const [key, value] = arg.replace(/^--/, '').split('=');
    return [key ?? '', value ?? '1'];
  }),
);
const limit = Number.parseInt(args.get('limit') ?? '100000', 10);
const concurrency = Number.parseInt(args.get('concurrency') ?? '6', 10);
const referer = optional('ALLOHA_REFERER') ?? 'https://ru.yummyani.me/';

const sql = localSql(optional('LOCAL_DB') ?? 'catalog.db');
await sql.execute('PRAGMA busy_timeout = 15000');

const startedAt = Date.now();
const store = createStore(sql);

if (args.has('refresh')) {
  const ids = await store.readPlayableIds(limit);
  if (!ids.ok) {
    console.error(JSON.stringify({ error: ids.error }));
    process.exit(1);
  }
  let done = 0;
  for (let index = 0; index < ids.value.length; index += 500) {
    const chunk = ids.value.slice(index, index + 500);
    const refreshed = await store.refreshPlayerMeta(chunk);
    if (!refreshed.ok) {
      console.error(JSON.stringify({ error: refreshed.error, refreshed: done }));
      process.exit(1);
    }
    done += chunk.length;
  }
  console.log(
    JSON.stringify({ refreshed: done, seconds: Math.round((Date.now() - startedAt) / 100) / 10 }),
  );
  process.exit(0);
}

const result = await runSeasons({
  store,
  source: createAllohaSeasons({ referer }),
  logger: (event) => console.log(JSON.stringify(event)),
  config: { limit, concurrency },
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
    replaced: report.replaced,
    skipped: report.skipped,
    players: report.players,
    failed: report.failures.length,
    seconds: Math.round((Date.now() - startedAt) / 100) / 10,
  }),
);
