import postgres from 'postgres';
import type { Cell } from './rows';

export type SqlArg =
  | string
  | number
  | bigint
  | boolean
  | Uint8Array
  | ArrayBuffer
  | null
  | undefined
  | readonly SqlArg[];
export type SqlArgs = readonly SqlArg[] | Record<string, SqlArg>;
export type SqlRow = Record<string, Cell>;
export type SqlStatement = { sql: string; args?: SqlArgs };
export type SqlResult = { rows: SqlRow[]; rowsAffected: number };

export type Sql = {
  execute(statement: SqlStatement | string, args?: SqlArgs): Promise<SqlResult>;
  batch(statements: readonly SqlStatement[]): Promise<SqlResult[]>;
  close(): Promise<void>;
};

export type PgOptions = { options?: string; max?: number };

const TYPES: Record<string, postgres.PostgresType> = {
  int8: {
    from: [20],
    serialize: (value: string | number) => String(value),
    parse: (raw: string) => Number(raw),
  },
  numeric: {
    from: [1700],
    serialize: (value: string | number) => String(value),
    parse: (raw: string) => Number(raw),
  },
  json: {
    from: [114, 3802],
    serialize: (value: string | number) => String(value),
    parse: (raw: string) => raw,
  },
};

const NAMED = /@(\w+)/g;
const POSITIONAL = /\?/g;

function value(arg: SqlArg): postgres.SerializableParameter {
  if (arg === undefined) return null;
  if (arg instanceof ArrayBuffer) return new Uint8Array(arg);
  if (Array.isArray(arg))
    return (arg as readonly SqlArg[]).map(value) as unknown as postgres.SerializableParameter;
  return arg as postgres.SerializableParameter;
}

function position(statement: SqlStatement): {
  text: string;
  values: postgres.SerializableParameter[];
} {
  const args = statement.args;
  if (args === undefined) return { text: statement.sql, values: [] };
  if (Array.isArray(args)) {
    let index = 0;
    const text = statement.sql.replace(POSITIONAL, () => `$${String(++index)}`);
    return { text, values: args.map(value) };
  }
  const record = args as Record<string, SqlArg>;
  const values: postgres.SerializableParameter[] = [];
  const numbered = new Map<string, number>();
  const text = statement.sql.replace(NAMED, (_match, name: string) => {
    const known = numbered.get(name);
    if (known !== undefined) return `$${String(known)}`;
    values.push(value(record[name] ?? null));
    numbered.set(name, values.length);
    return `$${String(values.length)}`;
  });
  return { text, values };
}

export function pgSql(connectionString: string, config: PgOptions = {}): Sql {
  const client = postgres(connectionString, {
    max: config.max ?? 10,
    types: TYPES,
    transform: { undefined: null },
    onnotice: () => undefined,
    ...(config.options === undefined ? {} : { connection: { options: config.options } }),
  });

  type Scope = postgres.Sql | postgres.TransactionSql;

  async function run(scope: Scope, statement: SqlStatement): Promise<SqlResult> {
    const { text, values } = position(statement);
    const rows = await scope.unsafe(text, values);
    return { rows: rows as unknown as SqlRow[], rowsAffected: rows.count ?? rows.length };
  }

  function statement(statement: SqlStatement | string, args?: SqlArgs): SqlStatement {
    if (typeof statement === 'string') {
      return args === undefined ? { sql: statement } : { sql: statement, args };
    }
    return statement;
  }

  return {
    async execute(statement_, args) {
      return run(client, statement(statement_, args));
    },
    async batch(statements) {
      if (statements.length === 0) return [];
      return client.begin(async (tx) => {
        const results: SqlResult[] = [];
        for (const item of statements) results.push(await run(tx, item));
        return results;
      });
    },
    async close() {
      await client.end({ timeout: 5 });
    },
  };
}
