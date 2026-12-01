import { z } from 'zod';

const Voiceover = z.object({
  id: z.number(),
  name: z.string().catch(''),
});

export const VibixVideoSchema = z.object({
  id: z.number(),
  name: z.string().catch(''),
  name_rus: z.string().nullable().catch(null),
  name_eng: z.string().nullable().catch(null),
  name_original: z.string().nullable().catch(null),
  year: z.union([z.number(), z.string()]).nullable().catch(null),
  kp_id: z.number().nullable().catch(null),
  imdb_id: z.string().nullable().catch(null),
  embed_code: z.string().catch(''),
  iframe_url: z.string().catch(''),
  poster_url: z.string().nullable().catch(null),
  backdrop_url: z.string().nullable().catch(null),
  voiceovers: z.array(Voiceover).catch([]),
});

export type VibixVideo = z.infer<typeof VibixVideoSchema>;

export const VibixSearchSchema = z.object({
  data: z.array(VibixVideoSchema).catch([]),
});

const Numberish = z.union([z.number(), z.string()]).catch(0);

export const VibixSerialSchema = z.object({
  id: z.number(),
  name: z.string().catch(''),
  seasons: z
    .array(
      z.object({
        name: Numberish,
        series: z.array(z.object({ id: z.number(), name: Numberish })).catch([]),
      }),
    )
    .nullable()
    .catch(null),
});

export type VibixSerial = z.infer<typeof VibixSerialSchema>;
