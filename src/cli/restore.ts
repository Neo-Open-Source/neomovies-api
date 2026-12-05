import { spawn } from 'node:child_process';
import { createReadStream } from 'node:fs';
import { pipeline } from 'node:stream/promises';
import { createGunzip } from 'node:zlib';
import { env, loadEnvFile } from './env';

loadEnvFile();

const file = process.argv[2];
if (file === undefined) throw new Error('usage: npm run restore -- <dump.sql[.gz]>');

const source = file.endsWith('.gz')
  ? createReadStream(file).pipe(createGunzip())
  : createReadStream(file);

const child = spawn('psql', ['--set', 'ON_ERROR_STOP=1', '--dbname', env('DATABASE_URL')], {
  stdio: ['pipe', 'inherit', 'inherit'],
});
const done = new Promise<void>((resolve, reject) => {
  child.on('error', reject);
  child.on('exit', (code) => {
    if (code === 0) resolve();
    else reject(new Error(`psql exited with code ${String(code)}`));
  });
});
await pipeline(source, child.stdin);
await done;
console.log(JSON.stringify({ restored: file }));
