import { errorMessage, fail, ok, type Result } from '../../../core/result';
import type { Sql, SqlArg, SqlRow } from '../client';

export type Arg = SqlArg;
export type Stmt = { sql: string; args: Record<string, Arg> };

const BATCH_SIZE = 80;
const PARAM_LIMIT = 30_000;

export function chunks<T>(items: readonly T[], size = BATCH_SIZE): T[][] {
  const result: T[][] = [];
  for (let index = 0; index < items.length; index += size)
    result.push(items.slice(index, index + size));
  return result;
}

type Template = {
  head: string;
  body: string;
  tail: string;
  params: number;
};

const TEMPLATES = new Map<string, Template | null>();

function parseTemplate(sql: string): Template | null {
  const cached = TEMPLATES.get(sql);
  if (cached !== undefined) return cached;
  const parsed = readTemplate(sql);
  TEMPLATES.set(sql, parsed);
  return parsed;
}

function readTemplate(sql: string): Template | null {
  const match = /VALUES\s*\(/i.exec(sql);
  if (match === null) return null;
  const open = match.index + match[0].length - 1;
  let depth = 0;
  for (let index = open; index < sql.length; index += 1) {
    const char = sql.charAt(index);
    if (char === '(') depth += 1;
    else if (char === ')') {
      depth -= 1;
      if (depth !== 0) continue;
      const body = sql.slice(open + 1, index);
      const head = sql.slice(0, open);
      const tail = sql.slice(index + 1);
      if (/@\w+/.test(head) || /@\w+/.test(tail)) return null;
      const names = new Set([...body.matchAll(/@(\w+)/g)].map((one) => one[1] ?? ''));
      names.delete('');
      if (names.size === 0) return null;
      return { head, body, tail, params: names.size };
    }
  }
  return null;
}

function rowsPerStatement(template: Template, size: number): number {
  return Math.max(1, Math.min(size, Math.floor(PARAM_LIMIT / template.params)));
}

function buildBulk(
  template: Template,
  rows: readonly Record<string, Arg>[],
): { text: string; values: SqlArg[] } {
  const values: SqlArg[] = [];
  const tuples = rows.map((row) => {
    const indexes = new Map<string, number>();
    const body = template.body.replace(/@(\w+)/g, (_match, name: string) => {
      const known = indexes.get(name);
      if (known !== undefined) return `$${String(known)}`;
      values.push(row[name] ?? null);
      indexes.set(name, values.length);
      return `$${String(values.length)}`;
    });
    return `(${body})`;
  });
  return { text: `${template.head}${tuples.join(',')}${template.tail}`, values };
}

export async function bulkRows(
  sql: Sql,
  statement: string,
  rows: readonly Record<string, Arg>[],
  size = BATCH_SIZE,
): Promise<Result<SqlRow[]>> {
  const template = parseTemplate(statement);
  if (template === null) return fail('statement has no values to bulk');
  if (rows.length === 0) return ok([]);
  const output: SqlRow[] = [];
  for (const chunk of chunks(rows, rowsPerStatement(template, size))) {
    const { text, values } = buildBulk(template, chunk);
    try {
      const result = await sql.execute({ sql: text, args: values });
      output.push(...result.rows);
    } catch (error) {
      return fail(errorMessage(error));
    }
  }
  return ok(output);
}

export function bulkGroups(statements: readonly Stmt[]): Stmt[] {
  const order: string[] = [];
  const bySql = new Map<string, Stmt[]>();
  for (const statement of statements) {
    const group = bySql.get(statement.sql);
    if (group === undefined) {
      bySql.set(statement.sql, [statement]);
      order.push(statement.sql);
      continue;
    }
    group.push(statement);
  }
  return order.flatMap<Stmt>((key) => bySql.get(key) ?? []);
}

// Statements are grouped by their template so one round trip carries many rows.
// Groups keep the order of first appearance, which keeps every delete ahead of the
// inserts that replace it.
export async function apply(
  sql: Sql,
  statements: readonly Stmt[],
  size = BATCH_SIZE,
): Promise<Result<void>> {
  let index = 0;
  const grouped = bulkGroups(statements);
  while (index < grouped.length) {
    const first = grouped[index];
    if (first === undefined) break;
    const group: Stmt[] = [];
    while (index < grouped.length) {
      const next = grouped[index];
      if (next === undefined || next.sql !== first.sql) break;
      group.push(next);
      index += 1;
    }
    const template = parseTemplate(first.sql);
    if (template === null) {
      try {
        await sql.batch(group);
      } catch (error) {
        return fail(errorMessage(error));
      }
      continue;
    }
    const bulk = await bulkRows(
      sql,
      first.sql,
      group.map((one) => one.args),
      size,
    );
    if (bulk.ok) continue;
    try {
      await sql.batch(group);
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
