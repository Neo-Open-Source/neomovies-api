import type { KpPosterSource } from '../../core/posters';
import { errorMessage, fail, ok, type Result } from '../../core/result';

const HOST = 'https://st.kp.yandex.net/images/film_big';

export function createKpPosters(): KpPosterSource {
  return {
    async poster(kp: number): Promise<Result<string | null>> {
      const url = `${HOST}/${kp}.jpg`;
      try {
        const response = await fetch(url, {
          method: 'HEAD',
          headers: { 'User-Agent': 'NeoWatch/5.0' },
          signal: AbortSignal.timeout(8_000),
        });
        if (!response.ok) return ok(null);
        const type = response.headers.get('content-type') ?? '';
        const length = Number(response.headers.get('content-length') ?? 0);
        if (!type.startsWith('image/jpeg')) return ok(null);
        if (Number.isFinite(length) && length > 0 && length < 20_000) return ok(null);
        return ok(url);
      } catch (error) {
        return fail(errorMessage(error));
      }
    },
  };
}
