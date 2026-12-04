import { spawn } from 'node:child_process';
import { createReadStream } from 'node:fs';
import { pipeline } from 'node:stream/promises';
import { createGunzip } from 'node:zlib';
import { remoteSql } from '../adapters/libsql/client';
import { env, loadEnvFile } from './env';

loadEnvFile();

const file = process.argv[2];
if (file === undefined)
  throw new Error('usage: npm run restore -- <dump.sql[.gz]> [--local path.db]');

const source = file.endsWith('.gz')
  ? createReadStream(file).pipe(createGunzip())
  : createReadStream(file);

const BATCH_BYTES = 4_000_000;

function cutStatements(buffer: string): { statements: string[]; rest: string } {
  const statements: string[] = [];
  let start = 0;
  let quoted = false;
  for (let index = 0; index < buffer.length; index += 1) {
    const char = buffer[index];
    if (char === "'") {
      if (quoted && buffer[index + 1] === "'") {
        index += 1;
        continue;
      }
      quoted = !quoted;
    } else if (char === ';' && !quoted) {
      const statement = buffer.slice(start, index + 1).trim();
      if (statement !== '') statements.push(statement);
      start = index + 1;
    }
  }
  return { statements, rest: buffer.slice(start) };
}

async function restoreLocal(path: string): Promise<void> {
  const child = spawn('sqlite3', [path], { stdio: ['pipe', 'inherit', 'inherit'] });
  const done = new Promise<void>((resolve, reject) => {
    child.on('error', reject);
    child.on('exit', (code) => {
      if (code === 0) resolve();
      else reject(new Error(`sqlite3 exited with code ${String(code)}`));
    });
  });
  await pipeline(source, child.stdin);
  await done;
}

async function restoreRemote(): Promise<void> {
  const sql = remoteSql(env('TURSO_DATABASE_URL'), env('TURSO_AUTH_TOKEN'));
  let buffer = '';
  let batch: string[] = [];
  let bytes = 0;

  const push = async (statement: string): Promise<void> => {
    if (statement === 'BEGIN TRANSACTION;' || statement === 'COMMIT;') return;
    batch.push(statement);
    bytes += statement.length;
    if (bytes < BATCH_BYTES) return;
    await sql.executeMultiple(batch.join('\n'));
    batch = [];
    bytes = 0;
  };

  for await (const chunk of source) {
    buffer += String(chunk);
    if (buffer.length < BATCH_BYTES) continue;
    const cut = cutStatements(buffer);
    buffer = cut.rest;
    for (const statement of cut.statements) await push(statement);
  }
  const tail = cutStatements(buffer);
  for (const statement of tail.statements) await push(statement);
  if (batch.length > 0) await sql.executeMultiple(batch.join('\n'));
}

if (process.argv[3] === '--local') {
  await restoreLocal(process.argv[4] ?? 'restore.db');
} else {
  await restoreRemote();
}
console.log(JSON.stringify({ restored: file }));
