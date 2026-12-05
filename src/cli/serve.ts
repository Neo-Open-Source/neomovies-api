import { createServer, type IncomingMessage, type ServerResponse } from 'node:http';
import { Readable } from 'node:stream';
import { createApp } from '../adapters/http/app';
import { createStore } from '../adapters/pg/store';
import { valkeyCache } from '../adapters/valkey/cache';
import { createYaniCollections } from '../adapters/yani/collections';
import { openSql } from './db';
import { loadEnvFile, optional } from './env';

loadEnvFile();

const port = Number(optional('API_PORT') ?? '8787');
const host = optional('API_HOST') ?? '127.0.0.1';
const store = createStore(openSql());
const cache =
  optional('CACHE_ENABLED') === 'false'
    ? undefined
    : valkeyCache(optional('VALKEY_URL') ?? 'redis://127.0.0.1:6379');
const app = createApp({
  store,
  ...(cache === undefined ? {} : { cache }),
  collections: createYaniCollections({
    baseUrl: optional('YANI_API_URL') ?? 'https://api.yani.tv',
    appToken: optional('YANI_APP_TOKEN') ?? '',
  }),
});

async function toRequest(req: IncomingMessage): Promise<Request> {
  const url = new URL(req.url ?? '/', `http://${req.headers.host ?? `127.0.0.1:${port}`}`);
  const headers = new Headers();
  for (const [name, value] of Object.entries(req.headers)) {
    if (value === undefined) continue;
    headers.set(name, Array.isArray(value) ? value.join(', ') : value);
  }
  const method = req.method ?? 'GET';
  const body =
    method === 'GET' || method === 'HEAD' ? undefined : (Readable.toWeb(req) as ReadableStream);
  return new Request(url, {
    method,
    headers,
    ...(body === undefined ? {} : ({ body, duplex: 'half' } as RequestInit)),
  });
}

async function handle(req: IncomingMessage, res: ServerResponse): Promise<void> {
  const response = await app.fetch(await toRequest(req), {}, {} as Parameters<typeof app.fetch>[2]);
  const headers: Record<string, string> = {};
  response.headers.forEach((value, name) => {
    headers[name] = value;
  });
  res.writeHead(response.status, headers);
  if (response.body === null) {
    res.end();
    return;
  }
  await new Promise<void>((resolve, reject) => {
    Readable.fromWeb(response.body as never)
      .on('error', reject)
      .on('end', resolve)
      .pipe(res);
  });
}

createServer((req, res) => {
  handle(req, res).catch((error: unknown) => {
    console.error(error);
    if (!res.headersSent) res.writeHead(500, { 'content-type': 'text/plain; charset=utf-8' });
    res.end('internal error');
  });
}).listen(port, host, () => {
  console.log(JSON.stringify({ listening: `http://${host}:${port}` }));
});
