import { gzipSync } from 'node:zlib';
import type { Value } from '@libsql/client';
import { AwsClient } from 'aws4fetch';
import { remoteSql } from '../adapters/libsql/client';
import { env, loadEnvFile, optional } from './env';

const quote = (name: string): string => `"${name.replaceAll('"', '""')}"`;

function literal(value: Value): string {
  if (value === null) return 'NULL';
  if (typeof value === 'number' || typeof value === 'bigint') return String(value);
  if (typeof value === 'string') return `'${value.replaceAll("'", "''")}'`;
  return `X'${Buffer.from(value).toString('hex')}'`;
}

async function dump(sql: ReturnType<typeof remoteSql>): Promise<string> {
  const version = await sql.execute('PRAGMA user_version');
  const schema = await sql.execute(
    "SELECT type, name, sql FROM sqlite_master WHERE name NOT LIKE 'sqlite_%' AND sql IS NOT NULL ORDER BY CASE type WHEN 'table' THEN 0 ELSE 1 END, name",
  );
  const lines = [
    '-- neowatch catalog dump',
    `-- generated: ${new Date().toISOString()}`,
    `-- schema_version: ${String(version.rows[0]?.[0] ?? 0)}`,
    'BEGIN TRANSACTION;',
  ];

  for (const entry of schema.rows) {
    const statement = entry[2];
    if (typeof statement !== 'string') continue;
    lines.push(`${statement.trim().replace(/;$/, '')};`);
    if (entry[0] !== 'table') continue;

    const name = String(entry[1]);
    const data = await sql.execute(`SELECT * FROM ${quote(name)}`);
    const columns = data.columns.map(quote);
    for (const row of data.rows) {
      const values = data.columns.map((_, index) => literal(row[index] ?? null));
      lines.push(
        `INSERT INTO ${quote(name)} (${columns.join(', ')}) VALUES (${values.join(', ')});`,
      );
    }
  }

  lines.push('COMMIT;');
  return `${lines.join('\n')}\n`;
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
const text = await dump(sql);
if (process.argv[2] === '--stdout') {
  process.stdout.write(text);
} else {
  const payload = new Uint8Array(gzipSync(text));
  await upload(payload.buffer as ArrayBuffer);
}
