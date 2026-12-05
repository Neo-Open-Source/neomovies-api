import { createStore } from '../adapters/pg/store';
import { openSql } from './db';
import { loadEnvFile } from './env';

loadEnvFile();

const sql = openSql();
const result = await createStore(sql).migrate();
console.log(JSON.stringify(result));
await sql.close();
