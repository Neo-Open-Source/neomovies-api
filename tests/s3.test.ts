import { afterEach, expect, test } from 'vitest';
import { s3Snapshot } from '../src/adapters/orama/s3';

const original = globalThis.fetch;

type Call = { url: string; method: string; headers: Headers; body: string | null };

function stubFetch(status: number, body: string | null = null): Call[] {
  const calls: Call[] = [];
  globalThis.fetch = async (input, init) => {
    const request = new Request(input as string, init);
    calls.push({
      url: request.url,
      method: request.method,
      headers: request.headers,
      body: request.body === null ? null : await request.text(),
    });
    return new Response(body, { status });
  };
  return calls;
}

const options = {
  endpoint: 'https://account.r2.cloudflarestorage.com/',
  bucket: 'neowatch-search',
  accessKeyId: 'key',
  secretAccessKey: 'secret',
};

afterEach(() => {
  globalThis.fetch = original;
});

test('put signs the request and forwards metadata', async () => {
  const calls = stubFetch(200);
  const store = s3Snapshot(options);

  await store.put('catalog.json', '[]', {
    httpMetadata: { contentType: 'application/json' },
    customMetadata: { generatedAt: '123' },
  });

  expect(calls).toHaveLength(1);
  const [call] = calls;
  expect(call?.method).toBe('PUT');
  expect(call?.url).toBe('https://account.r2.cloudflarestorage.com/neowatch-search/catalog.json');
  expect(call?.headers.get('content-type')).toBe('application/json');
  expect(call?.headers.get('x-amz-meta-generatedat')).toBe('123');
  expect(call?.headers.get('authorization')).toContain('AWS4-HMAC-SHA256');
  expect(call?.body).toBe('[]');
});

test('put throws when the object store refuses the write', async () => {
  stubFetch(403);
  const store = s3Snapshot(options);

  await expect(store.put('catalog.json', '[]')).rejects.toThrow('snapshot put failed: 403');
});

test('get returns null for a missing snapshot', async () => {
  stubFetch(404);
  const store = s3Snapshot(options);

  expect(await store.get('catalog.json')).toBeNull();
});

test('get reads the snapshot body', async () => {
  stubFetch(200, '[{"id":"1"}]');
  const store = s3Snapshot(options);

  const object = await store.get('catalog.json');
  expect(await object?.text()).toBe('[{"id":"1"}]');
});

test('keys are encoded per path segment', async () => {
  const calls = stubFetch(200);
  const store = s3Snapshot(options);

  await store.put('folder/catalog 1.json', '[]');

  expect(calls[0]?.url).toBe(
    'https://account.r2.cloudflarestorage.com/neowatch-search/folder/catalog%201.json',
  );
});
