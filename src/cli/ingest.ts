import type { IngestEnv } from '../workers/ingest/context';
import { runStage, STAGES, type Stage } from '../workers/ingest/stages';
import { env, loadEnvFile, optional } from './env';

function stagesFrom(argv: readonly string[]): readonly Stage[] {
  const names = argv.flatMap((value) => value.split(',')).filter((value) => value !== '');
  if (names.length === 0) throw new Error(`stage must be one of ${STAGES.join(', ')}`);
  for (const name of names) {
    if (!(STAGES as readonly string[]).includes(name)) {
      throw new Error(`unknown stage "${name}", expected one of ${STAGES.join(', ')}`);
    }
  }
  return names as readonly Stage[];
}

async function main(): Promise<void> {
  loadEnvFile();
  const stages = stagesFrom(process.argv.slice(2));

  const envs: IngestEnv = {
    DATABASE_URL: env('DATABASE_URL'),
    TMDB_API_KEY: optional('TMDB_API_KEY'),
    ALLOHA_API_URL: optional('ALLOHA_API_URL'),
    ALLOHA_TOKEN: optional('ALLOHA_TOKEN'),
    CATALOG_PAGES: optional('CATALOG_PAGES'),
    CATALOG_FULL: optional('CATALOG_FULL'),
    SEED_LIMIT: optional('SEED_LIMIT'),
    SEED_BATCH: optional('SEED_BATCH'),
    POSTER_LIMIT: optional('POSTER_LIMIT'),
    POSTER_BATCH: optional('POSTER_BATCH'),
    POSTER_CONCURRENCY: optional('POSTER_CONCURRENCY'),
    ART_LIMIT: optional('ART_LIMIT'),
    ART_CONCURRENCY: optional('ART_CONCURRENCY'),
    YANI_API_URL: optional('YANI_API_URL'),
    YANI_APP_TOKEN: optional('YANI_APP_TOKEN'),
    SHIKIMORI_API_URL: optional('SHIKIMORI_API_URL'),
    SHIKIMORI_ROLES_URL: optional('SHIKIMORI_ROLES_URL'),
    COLLAPSE_SEARCH_URL: optional('COLLAPSE_SEARCH_URL'),
    COLLAPSE_EMBED_URL: optional('COLLAPSE_EMBED_URL'),
    COLLAPSE_TOKEN: optional('COLLAPSE_TOKEN'),
    KODIK_API_URL: optional('KODIK_API_URL'),
    KODIK_TOKEN: optional('KODIK_TOKEN'),
    VIBIX_API_URL: optional('VIBIX_API_URL'),
    VIBIX_EMBED_URL: optional('VIBIX_EMBED_URL'),
    VIBIX_API_TOKEN: optional('VIBIX_API_TOKEN'),
  };

  let failed = false;
  for (const stage of stages) {
    const started = performance.now();
    const result = await runStage(envs, stage);
    const ms = Math.round(performance.now() - started);
    if (result.ok) {
      console.log(JSON.stringify({ stage, ms, report: result.value }));
      continue;
    }
    failed = true;
    console.error(JSON.stringify({ stage, ms, error: result.error }));
  }
  if (failed) process.exitCode = 1;
}

await main().catch((error: unknown) => {
  console.error(error instanceof Error ? error.message : String(error));
  process.exitCode = 1;
});
