import { type Client, createClient as createNodeClient } from '@libsql/client';
import { createClient as createWebClient } from '@libsql/client/web';

export type Sql = Client;

export function remoteSql(url: string, authToken: string): Sql {
  return createWebClient({ url, authToken, concurrency: 8 });
}

export function localSql(path: string): Sql {
  return createNodeClient({ url: `file:${path}` });
}
