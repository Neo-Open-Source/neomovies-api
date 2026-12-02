import type { Context } from 'hono';

export type Success<T> = { success: true; data: T };
export type Failure = { success: false; error: string };

type FailStatus = 400 | 404 | 502 | 503;

export function ok<T>(c: Context, data: T): Response {
  const body: Success<T> = { success: true, data };
  return c.json(body);
}

export function fail(c: Context, error: string, status: FailStatus): Response {
  const body: Failure = { success: false, error };
  return c.json(body, status);
}

export function storeFail(c: Context, error: string): Response {
  return fail(c, error, 502);
}
