import { z } from 'zod';

const Text = z.string().catch('');

const Translation = z
  .object({
    name: Text,
    translation: Text,
    iframe: Text,
    date: Text,
  })
  .catch({ name: '', translation: '', iframe: '', date: '' });

const Episode = z
  .object({
    iframe: Text,
    translation: z.record(z.string(), Translation).catch({}),
  })
  .catch({ iframe: '', translation: {} });

const Season = z
  .object({
    iframe: Text,
    episodes: z.record(z.string(), Episode).catch({}),
  })
  .catch({ iframe: '', episodes: {} });

export const AllohaDataSchema = z
  .object({
    name: Text,
    original_name: Text,
    year: z.coerce.number().catch(0),
    id_kp: z.coerce.number().catch(0),
    id_imdb: Text,
    id_tmdb: z.coerce.number().catch(0),
    token_movie: Text,
    iframe: Text,
    translation_iframe: z.record(z.string(), Translation).catch({}),
    seasons: z.record(z.string(), Season).catch({}),
    rating_kp: z.coerce.number().catch(0),
    rating_imdb: z.coerce.number().catch(0),
  })
  .catch({
    name: '',
    original_name: '',
    year: 0,
    id_kp: 0,
    id_imdb: '',
    id_tmdb: 0,
    token_movie: '',
    iframe: '',
    translation_iframe: {},
    seasons: {},
    rating_kp: 0,
    rating_imdb: 0,
  });

export const AllohaDetailSchema = z.object({
  status: Text,
  error_info: Text.nullish(),
  data: AllohaDataSchema.nullable().catch(null),
});

export type AllohaData = z.infer<typeof AllohaDetailSchema>['data'];
export type AllohaListItem = z.infer<typeof AllohaDataSchema> & {
  country: string;
  category_id: number;
  date: string;
};
export type AllohaTranslation = z.infer<typeof Translation>;
