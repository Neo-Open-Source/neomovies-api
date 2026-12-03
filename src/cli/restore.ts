import { readFileSync } from 'node:fs';
import { gunzipSync } from 'node:zlib';
import { localSql, remoteSql } from '../adapters/libsql/client';
import { env, loadEnvFile } from './env';

loadEnvFile();

const file = process.argv[2];
if (file === undefined)
  throw new Error('usage: npm run restore -- <dump.sql[.gz]> [--local path.db]');

const raw = readFileSync(file);
const text = file.endsWith('.gz') ? gunzipSync(raw).toString('utf8') : raw.toString('utf8');
const sql =
  process.argv[3] === '--local'
    ? localSql(process.argv[4] ?? 'restore.db')
    : remoteSql(env('TURSO_DATABASE_URL'), env('TURSO_AUTH_TOKEN'));

await sql.executeMultiple(text);
console.log(JSON.stringify({ restored: file, bytes: text.length }));
