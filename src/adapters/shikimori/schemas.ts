import { z } from 'zod';

const Image = z
  .object({
    original: z.string().nullable().default(null),
    preview: z.string().nullable().default(null),
  })
  .catch({ original: null, preview: null });

export const ShikimoriListSchema = z.array(
  z.object({
    id: z.number(),
    name: z.string(),
    russian: z.string().nullable().default(null),
    image: Image,
    score: z.string().nullable().default(null),
    status: z.string().catch(''),
    kind: z.string().catch(''),
    aired_on: z.string().nullable().default(null),
  }),
);

export const ShikimoriRelatedSchema = z.array(
  z.object({
    relation: z.string().catch(''),
    anime: z
      .object({
        id: z.number(),
        name: z.string().catch(''),
        russian: z.string().nullable().default(null),
        kind: z.string().catch(''),
        aired_on: z.string().nullable().default(null),
        image: Image,
      })
      .nullable()
      .default(null),
  }),
);

export const ShikimoriScreenshotSchema = z
  .array(z.object({ original: z.string(), preview: z.string().nullish() }))
  .catch([]);

export const ShikimoriRolesSchema = z.array(
  z.object({
    roles_russian: z.array(z.string()).catch([]),
    character: z
      .object({
        id: z.number(),
        name: z.string(),
        russian: z.string().nullable().default(null),
        image: Image,
      })
      .nullable()
      .catch(null),
    person: z
      .object({
        name: z.string().catch(''),
        russian: z.string().nullable().default(null),
      })
      .nullable()
      .catch(null),
  }),
);
