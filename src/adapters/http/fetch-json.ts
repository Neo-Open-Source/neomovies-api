import type { ZodType } from 'zod';
import { errorMessage, fail, ok, type Result } from '../../core/result';

export type FetchOptions = {
  headers?: Record<string, string>;
  timeoutMs?: number;
  attempts?: number;
  body?: unknown;
};

function redact(url: string): string {
  try {
    const parsed = new URL(url);
    return `${parsed.origin}${parsed.pathname}`;
  } catch {
    return '[invalid-url]';
  }
}

function backoff(attempt: number): number {
  return Math.min(2_000, 200 * 2 ** (attempt - 1)) + Math.floor(Math.random() * 100);
}

function wait(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

async function request(url: string, options: FetchOptions): Promise<Result<Response>> {
  const attempts = options.attempts ?? 3;
  const timeoutMs = options.timeoutMs ?? 12_000;
  let last = 'network error';
  for (let attempt = 1; attempt <= attempts; attempt += 1) {
    try {
      const signal = AbortSignal.timeout(timeoutMs);
      const response =
        options.body === undefined
          ? options.headers === undefined
            ? await fetch(url, { signal })
            : await fetch(url, { signal, headers: options.headers })
          : await fetch(url, {
              method: 'POST',
              signal,
              body: JSON.stringify(options.body),
              headers: { 'content-type': 'application/json', ...options.headers },
            });
      if (response.status === 429 || response.status >= 500) {
        last = `HTTP ${response.status} at ${redact(url)}`;
        if (attempt < attempts) {
          const retryAfter = Number(response.headers.get('retry-after'));
          await wait(
            Number.isFinite(retryAfter) && retryAfter > 0
              ? Math.min(retryAfter * 1_000, 5_000)
              : backoff(attempt),
          );
          continue;
        }
        return fail(last);
      }
      if (!response.ok) return fail(`HTTP ${response.status} at ${redact(url)}`);
      return ok(response);
    } catch (error) {
      last = `${errorMessage(error)} at ${redact(url)}`;
      if (attempt < attempts) await wait(backoff(attempt));
    }
  }
  return fail(last);
}

export async function fetchJson<T>(
  url: string,
  schema: ZodType<T>,
  options: FetchOptions = {},
): Promise<Result<T>> {
  const response = await request(url, options);
  if (!response.ok) return fail(response.error);
  let body: unknown;
  try {
    body = await response.value.json();
  } catch (error) {
    return fail(`invalid response from ${redact(url)}: ${errorMessage(error)}`);
  }
  const parsed = schema.safeParse(body);
  if (!parsed.success) {
    return fail(
      `invalid response from ${redact(url)}: ${parsed.error.issues[0]?.message ?? 'schema'}`,
    );
  }
  return ok(parsed.data);
}

export async function fetchText(url: string, options: FetchOptions = {}): Promise<Result<string>> {
  const response = await request(url, options);
  if (!response.ok) return fail(response.error);
  try {
    return ok(await response.value.text());
  } catch (error) {
    return fail(`${errorMessage(error)} at ${redact(url)}`);
  }
}
