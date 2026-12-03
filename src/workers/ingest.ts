import { createOramaEngine } from '../adapters/orama/engine';
import type { IngestEnv } from './ingest/context';
import { runStage, STAGES, type Stage } from './ingest/stages';

export type { IngestEnv } from './ingest/context';

export type IngestWorkerEnv = IngestEnv & { SEARCH_BUCKET: R2Bucket };

const CRON_STAGES: Record<string, Stage> = {
  '*/15 * * * *': 'pipeline',
  '17 * * * *': 'feeds',
  '23 3 * * *': 'anime',
  '47 4 * * *': 'movies',
  '13 5 * * *': 'collections',
};

const isStage = (value: string | null): value is Stage =>
  value !== null && (STAGES as readonly string[]).includes(value);

const search = (env: IngestWorkerEnv) => createOramaEngine(env.SEARCH_BUCKET);

export default {
  async scheduled(
    controller: ScheduledController,
    env: IngestWorkerEnv,
    ctx: ExecutionContext,
  ): Promise<void> {
    const stage = CRON_STAGES[controller.cron];
    if (stage === undefined) return;
    ctx.waitUntil(
      runStage(env, stage, search(env)).then((result) => {
        if (result.ok) console.log(JSON.stringify({ stage, report: result.value }));
        else console.error(JSON.stringify({ stage, error: result.error }));
      }),
    );
  },

  async fetch(request: Request, env: IngestWorkerEnv): Promise<Response> {
    if (request.method !== 'POST') return new Response('Method Not Allowed', { status: 405 });
    if (env.ADMIN_TOKEN === undefined || request.headers.get('x-admin-token') !== env.ADMIN_TOKEN) {
      return new Response('Unauthorized', { status: 401 });
    }

    const stage = new URL(request.url).searchParams.get('stage');
    if (!isStage(stage)) {
      return Response.json(
        { success: false, error: `stage must be ${STAGES.join(', ')}` },
        { status: 400 },
      );
    }

    try {
      const result = await runStage(env, stage, search(env));
      return Response.json(
        result.ok ? { success: true, data: result.value } : { success: false, error: result.error },
        { status: result.ok ? 200 : 502 },
      );
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      return Response.json({ success: false, error: message }, { status: 502 });
    }
  },
};
