import { pgSql, type Sql } from '../adapters/pg/client';
import { optional } from './env';

export const DEFAULT_DATABASE_URL = 'postgres:///neowatch';

export function openSql(): Sql {
  return pgSql(optional('DATABASE_URL') ?? DEFAULT_DATABASE_URL);
}
