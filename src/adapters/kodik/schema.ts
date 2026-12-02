import { z } from 'zod';

const Episode = z.object({
  link: z.string().catch(''),
  screenshots: z.array(z.string()).catch([]),
});

const Season = z.object({
  link: z.string().catch(''),
  episodes: z.record(z.string(), Episode).default({}),
});

export const KodikResultSchema = z.object({
  id: z.string().catch(''),
  title: z.string().catch(''),
  title_orig: z.string().nullable().catch(null),
  year: z.number().nullable().catch(null),
  kinopoisk_id: z.string().nullable().catch(null),
  imdb_id: z.string().nullable().catch(null),
  shikimori_id: z.string().nullable().catch(null),
  seasons: z.record(z.string(), Season).catch({}),
});

export const KodikSearchSchema = z.object({
  total: z.number().catch(0),
  results: z.array(KodikResultSchema).catch([]),
});

export type KodikResult = z.infer<typeof KodikResultSchema>;
