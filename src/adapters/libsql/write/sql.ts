import { errorMessage, fail, ok, type Result } from '../../../core/result';
import type { Sql } from '../client';

export type Arg = string | number | null;
export type Stmt = { sql: string; args: Record<string, Arg> };

const BATCH_SIZE = 80;

export function chunks<T>(items: readonly T[], size = BATCH_SIZE): T[][] {
  const result: T[][] = [];
  for (let index = 0; index < items.length; index += size)
    result.push(items.slice(index, index + size));
  return result;
}

export async function apply(
  sql: Sql,
  statements: readonly Stmt[],
  size = BATCH_SIZE,
): Promise<Result<void>> {
  for (const chunk of chunks(statements, size)) {
    try {
      await sql.batch(chunk);
    } catch (error) {
      return fail(errorMessage(error));
    }
  }
  return ok(undefined);
}

export async function idsForKeys(
  sql: Sql,
  keys: readonly string[],
): Promise<Result<Map<string, number>>> {
  const ids = new Map<string, number>();
  for (const chunk of chunks(keys, 400)) {
    const args: Record<string, Arg> = {};
    const names = chunk
      .map((key, index) => {
        args[`k${index}`] = key;
        return `@k${index}`;
      })
      .join(',');
    try {
      const result = await sql.execute({
        sql: `SELECT id, key FROM media WHERE key IN (${names})`,
        args,
      });
      for (const row of result.rows) ids.set(String(row.key), Number(row.id));
    } catch (error) {
      return fail(errorMessage(error));
    }
  }
  return ok(ids);
}
