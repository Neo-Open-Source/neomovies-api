import { once } from 'node:events';
import { createGzip } from 'node:zlib';
import type { Value } from '@libsql/client';
import { AwsClient } from 'aws4fetch';
import { remoteSql } from '../adapters/libsql/client';
import { TABLES } from '../adapters/libsql/schema';
import { env, loadEnvFile, optional } from './env';

const quote = (name: string): string => `"${name.replaceAll('"', '""')}"`;

const CHUNK = 2_000;

function literal(value: Value): string {
  if (value === null) return 'NULL';
  if (typeof value === 'number' || typeof value === 'bigint') return String(value);
  if (typeof value === 'string') return `'${value.replaceAll("'", "''")}'`;
  return `X'${Buffer.from(value).toString('hex')}'`;
}

async function dump(
  sql: ReturnType<typeof remoteSql>,
  emit: (line: string) => void,
): Promise<void> {
  const version = await sql.execute('PRAGMA user_version');
  const schemaVersion = Number(version.rows[0]?.[0] ?? 0);
  const owned = TABLES.map((name) => `'${name.replaceAll("'", "''")}'`).join(', ');
  const schema = await sql.execute(
    `SELECT type, name, sql FROM sqlite_master WHERE name NOT LIKE 'sqlite_%' AND sql IS NOT NULL
     AND tbl_name IN (${owned})
     ORDER BY CASE type WHEN 'table' THEN 0 ELSE 1 END, name`,
  );
  emit('-- neowatch catalog dump');
  emit(`-- generated: ${new Date().toISOString()}`);
  emit(`-- schema_version: ${String(schemaVersion)}`);
  if (Number.isFinite(schemaVersion)) emit(`PRAGMA user_version = ${String(schemaVersion)};`);
  emit('BEGIN TRANSACTION;');

  for (const entry of schema.rows) {
    const statement = entry[2];
    if (typeof statement !== 'string') continue;
    emit(`${statement.trim().replace(/;$/, '')};`);
    if (entry[0] !== 'table') continue;

    const name = String(entry[1]);
    const columns = await sql.execute(`SELECT * FROM ${quote(name)} LIMIT 0`);
    const names = columns.columns.map(quote);
    let cursor = 0;
    for (;;) {
      const data = await sql.execute({
        sql: `SELECT rowid AS dump_rowid, * FROM ${quote(name)}
              WHERE rowid > ? ORDER BY rowid LIMIT ?`,
        args: [cursor, CHUNK],
      });
      if (data.rows.length === 0) break;
      for (const row of data.rows) {
        cursor = Number(row[0]);
        const values = columns.columns.map((_, index) => literal(row[index + 1] ?? null));
        emit(`INSERT INTO ${quote(name)} (${names.join(', ')}) VALUES (${values.join(', ')});`);
      }
    }
  }

  emit('COMMIT;');
}

async function upload(body: ArrayBuffer): Promise<void> {
  const endpoint = optional('R2_ENDPOINT');
  const bucket = optional('R2_BUCKET');
  const accessKeyId = optional('R2_ACCESS_KEY_ID');
  const secretAccessKey = optional('R2_SECRET_ACCESS_KEY');
  if (
    endpoint === undefined ||
    bucket === undefined ||
    accessKeyId === undefined ||
    secretAccessKey === undefined
  ) {
    throw new Error('R2_* is not set, the dump was not uploaded');
  }

  const client = new AwsClient({ accessKeyId, secretAccessKey, service: 's3', region: 'auto' });
  const key = `backups/catalog-${new Date().toISOString().slice(0, 10)}.sql.gz`;
  const url = `${endpoint.replace(/\/+$/, '')}/${bucket}/${key}`;
  const response = await client.fetch(url, {
    method: 'PUT',
    body,
    headers: { 'content-type': 'application/gzip' },
  });
  if (!response.ok) throw new Error(`dump upload failed: ${response.status}`);
  console.log(JSON.stringify({ key, compressedBytes: body.byteLength }));
}

loadEnvFile();
const sql = remoteSql(env('TURSO_DATABASE_URL'), env('TURSO_AUTH_TOKEN'));

const BATCH_LINES = 1_000;

const batched = (write: (text: string) => void) => {
  let buffer: string[] = [];
  const emit = (line: string): void => {
    buffer.push(line);
    if (buffer.length >= BATCH_LINES) {
      write(`${buffer.join('\n')}\n`);
      buffer = [];
    }
  };
  const close = (): void => {
    if (buffer.length > 0) write(`${buffer.join('\n')}\n`);
    buffer = [];
  };
  return { emit, close };
};

if (process.argv[2] === '--stdout') {
  const sink = batched((text) => process.stdout.write(text));
  await dump(sql, sink.emit);
  sink.close();
} else {
  const gzip = createGzip();
  const chunks: Buffer[] = [];
  gzip.on('data', (chunk: Buffer) => chunks.push(chunk));
  const complete = once(gzip, 'end');
  const sink = batched((text) => gzip.write(text));
  await dump(sql, sink.emit);
  sink.close();
  gzip.end();
  await complete;
  const payload = Buffer.concat(chunks);
  await upload(
    payload.buffer.slice(
      payload.byteOffset,
      payload.byteOffset + payload.byteLength,
    ) as ArrayBuffer,
  );
}
