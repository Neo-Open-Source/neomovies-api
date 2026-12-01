import { z } from 'zod';
import type { Candidate, MediaDetail } from '../../core/domain';
import { emptyDetail } from '../../core/domain';
import type { Enricher } from '../../core/ports';
import { ok, type Result } from '../../core/result';
import { fetchJson } from '../http/fetch-json';

const Character = z.object({
  character: z.object({
    mal_id: z.number(),
    name: z.string().catch(''),
    images: z
      .object({
        webp: z.object({ image_url: z.string().catch('') }).catch({ image_url: '' }),
      })
      .catch({ webp: { image_url: '' } }),
  }),
  role: z.string().catch(''),
  voice_actors: z
    .array(
      z.object({
        person: z.object({
          name: z.string().catch(''),
          images: z
            .object({ jpg: z.object({ image_url: z.string().catch('') }).catch({ image_url: '' }) })
            .catch({ jpg: { image_url: '' } }),
        }),
        language: z.string().catch(''),
      }),
    )
    .catch([]),
});

const CharactersSchema = z.object({ data: z.array(Character).catch([]) });

export type TenraiConfig = {
  baseUrl?: string;
};

export function createTenraiEnricher(config: TenraiConfig = {}): Enricher {
  const base = config.baseUrl ?? 'https://api.tenrai.org/v1';

  return {
    name: 'tenrai',

    async enrich(candidate: Candidate): Promise<Result<MediaDetail>> {
      const detail = emptyDetail();
      const mal = candidate.externalIds.mal;
      if (mal === null) return ok(detail);
      const result = await fetchJson(`${base}/anime/${mal}/characters`, CharactersSchema, {
        timeoutMs: 15_000,
      });
      if (!result.ok) return ok(detail);
      for (const entry of result.value.data) {
        const image = entry.character.images.webp.image_url;
        if (image === '' || !image.startsWith('https://')) continue;
        const seiyuu = entry.voice_actors.find((actor) => actor.language === 'Japanese');
        detail.characters.push({
          id: entry.character.mal_id,
          name: entry.character.name,
          russian: null,
          image,
          role: entry.role.toLowerCase().includes('main') ? 'main' : 'support',
          seiyuu: seiyuu?.person.name ?? null,
          vaImage: seiyuu?.person.images.jpg.image_url ?? null,
        });
      }
      detail.characters.sort(
        (a, b) => Number(b.role === 'main') - Number(a.role === 'main') || a.id - b.id,
      );
      detail.characters = detail.characters.slice(0, 100);
      return ok(detail);
    },
  };
}
