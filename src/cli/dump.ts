import { spawn } from 'node:child_process';
import { once } from 'node:events';
import type { Readable } from 'node:stream';
import { createGzip } from 'node:zlib';
import { AwsClient } from 'aws4fetch';
import { env, loadEnvFile, optional } from './env';

loadEnvFile();

const DUMP_ARGS = ['--no-owner', '--no-acl', '--clean', '--if-exists'];

function spawnDump(url: string): { stdout: Readable; done: Promise<void> } {
  const child = spawn('pg_dump', [...DUMP_ARGS, '--dbname', url], {
    stdio: ['ignore', 'pipe', 'inherit'],
  });
  const stdout = child.stdout;
  if (stdout === null) throw new Error('pg_dump produced no stdout');
  const done = new Promise<void>((resolve, reject) => {
    child.on('error', reject);
    child.on('exit', (code) => {
      if (code === 0) resolve();
      else reject(new Error(`pg_dump exited with code ${String(code)}`));
    });
  });
  return { stdout, done };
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
    console.log(JSON.stringify({ uploaded: false, reason: 'R2_* is not set' }));
    return;
  }
  const client = new AwsClient({ accessKeyId, secretAccessKey, service: 's3', region: 'auto' });
  const key = `backups/catalog-${new Date().toISOString().slice(0, 10)}.sql.gz`;
  const target = `${endpoint.replace(/\/+$/, '')}/${bucket}/${key}`;
  const response = await client.fetch(target, {
    method: 'PUT',
    body,
    headers: { 'content-type': 'application/gzip' },
  });
  if (!response.ok) throw new Error(`dump upload failed: ${response.status}`);
  console.log(JSON.stringify({ uploaded: true, key, compressedBytes: body.byteLength }));
}

async function main(): Promise<void> {
  const { stdout, done } = spawnDump(env('DATABASE_URL'));

  if (process.argv[2] === '--stdout') {
    stdout.pipe(process.stdout);
    await done;
    return;
  }

  const gzip = createGzip();
  const chunks: Buffer[] = [];
  gzip.on('data', (chunk: Buffer) => chunks.push(chunk));
  const compressed = once(gzip, 'end');
  stdout.pipe(gzip);
  await done;
  await compressed;
  const payload = Buffer.concat(chunks);
  await upload(
    payload.buffer.slice(
      payload.byteOffset,
      payload.byteOffset + payload.byteLength,
    ) as ArrayBuffer,
  );
}

await main();
