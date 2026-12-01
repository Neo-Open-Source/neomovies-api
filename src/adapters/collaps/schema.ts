import { z } from 'zod';

const Id = z.union([z.string(), z.number()]).catch('');

const Result = z.object({
  id: z.number(),
  name: z.string().catch(''),
  origin_name: z.string().catch(''),
  year: z.coerce.number().catch(0),
  type: z.string().catch(''),
  kinopoisk_id: Id,
  imdb_id: Id,
  poster: z.string().catch(''),
  iframe_url: z.string().catch(''),
});

export const CollapsSearchSchema = z.object({
  results: z.array(Result).catch([]),
});

export type CollapsItem = z.infer<typeof Result>;
