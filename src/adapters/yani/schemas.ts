import { z } from 'zod';

const emptyPoster = {
  fullsize: null,
  big: null,
  medium: null,
  small: null,
  mega: null,
  huge: null,
};

const Poster = z
  .object({
    fullsize: z.string().nullable().default(null),
    big: z.string().nullable().default(null),
    medium: z.string().nullable().default(null),
    small: z.string().nullable().default(null),
    mega: z.string().nullable().default(null),
    huge: z.string().nullable().default(null),
  })
  .catch(emptyPoster);

const Rating = z.object({
  average: z.coerce.number().catch(0),
  counters: z.coerce.number().catch(0),
  kp_rating: z.coerce.number().catch(0),
  shikimori_rating: z.coerce.number().catch(0),
  myanimelist_rating: z.coerce.number().catch(0),
});

const Named = z.object({
  id: z.coerce.number().catch(0),
  title: z.string().catch(''),
  alias: z.string().catch(''),
});

const Status = z.object({
  alias: z.string().catch(''),
  value: z.coerce.number().catch(0),
});

const RemoteIds = z.object({
  shikimori_id: z.coerce.number().catch(0),
  myanimelist_id: z.coerce.number().catch(0),
  kp_id: z.coerce.number().catch(0),
  worldart_id: z.coerce.number().catch(0),
});

const Top = z.object({ global: z.coerce.number().catch(0), category: z.coerce.number().catch(0) });

const MinAge = z.object({ title: z.string().catch('') }).catch({ title: '' });

export const YaniListSchema = z.object({
  response: z
    .array(
      z.object({
        anime_id: z.number(),
        title: z.string(),
        description: z.string().nullable().default(null),
        poster: Poster,
        rating: Rating.catch({
          average: 0,
          counters: 0,
          kp_rating: 0,
          shikimori_rating: 0,
          myanimelist_rating: 0,
        }),
        year: z.coerce.number().catch(0),
        min_age: MinAge,
        views: z.coerce.number().catch(0),
        top: Top.nullable().catch(null),
        anime_status: Status.catch({ alias: '', value: 0 }),
        type: z
          .object({ alias: z.string().catch(''), name: z.string().catch('') })
          .catch({ alias: '', name: '' }),
        remote_ids: RemoteIds.catch({
          shikimori_id: 0,
          myanimelist_id: 0,
          kp_id: 0,
          worldart_id: 0,
        }),
        genres: z.array(Named).catch([]),
      }),
    )
    .catch([]),
});

export type YaniListItem = z.infer<typeof YaniListSchema>['response'][number];

const ViewingOrderItem = z.object({
  anime_id: z.number(),
  title: z.string(),
  year: z.coerce.number().catch(0),
  poster: Poster,
  type: z.object({ alias: z.string().catch('') }).catch({ alias: '' }),
});

const Episodes = z
  .object({
    next_date: z.coerce.number().catch(0),
    aired: z.coerce.number().catch(0),
    count: z.coerce.number().catch(0),
  })
  .catch({ next_date: 0, aired: 0, count: 0 });

const Screenshot = z
  .object({
    episode: z.string().catch(''),
    sizes: z.object({ small: z.string().nullish(), full: z.string().nullish() }).catch({}),
  })
  .catch({ episode: '', sizes: {} });

export const YaniDetailSchema = z.object({
  response: z
    .object({
      anime_id: z.number(),
      title: z.string(),
      description: z.string().nullable().default(null),
      poster: Poster,
      rating: Rating.catch({
        average: 0,
        counters: 0,
        kp_rating: 0,
        shikimori_rating: 0,
        myanimelist_rating: 0,
      }),
      year: z.coerce.number().catch(0),
      duration: z.coerce.number().catch(0),
      episodes: Episodes,
      random_screenshots: z.array(Screenshot).catch([]),
      other_titles: z.array(z.string()).catch([]),
      genres: z.array(Named).catch([]),
      anime_status: Status.catch({ alias: '', value: 0 }),
      remote_ids: RemoteIds.catch({
        shikimori_id: 0,
        myanimelist_id: 0,
        kp_id: 0,
        worldart_id: 0,
      }),
      viewing_order: z.array(ViewingOrderItem).catch([]),
    })
    .catch({
      anime_id: 0,
      title: '',
      description: null,
      poster: emptyPoster,
      rating: { average: 0, counters: 0, kp_rating: 0, shikimori_rating: 0, myanimelist_rating: 0 },
      year: 0,
      duration: 0,
      episodes: { next_date: 0, aired: 0, count: 0 },
      random_screenshots: [],
      other_titles: [],
      genres: [],
      anime_status: { alias: '', value: 0 },
      remote_ids: {
        shikimori_id: 0,
        myanimelist_id: 0,
        kp_id: 0,
        worldart_id: 0,
      },
      viewing_order: [],
    }),
});

export const YaniVideosSchema = z.object({
  response: z
    .array(
      z.object({
        video_id: z.number(),
        number: z.string().catch(''),
        iframe_url: z.string(),
        date: z.coerce.number().catch(0),
        data: z
          .object({ player: z.string().catch(''), dubbing: z.string().catch('') })
          .catch({ player: '', dubbing: '' }),
      }),
    )
    .catch([]),
});
