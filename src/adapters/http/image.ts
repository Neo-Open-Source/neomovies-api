import type { Context } from 'hono';
import { decodeRemoteImage, isRemoteImageHost } from '../../core/image-proxy';

type Upstream = { host: string; prefix: (size: string) => string; sizes: RegExp };

const KEY = /^[A-Za-z0-9._-]+$/;

const UPSTREAMS: Record<string, Record<string, Upstream>> = {
  yani: {
    poster: {
      host: 'https://static.yani.tv',
      prefix: (size) => `/posters/${size}`,
      sizes: /^(full|big|medium|small|mega|huge)$/,
    },
  },
  shikimori: {
    anime: {
      host: 'https://shikimori.rip',
      prefix: (size) => `/system/animes/${size}`,
      sizes: /^(original|preview|x96|x250|x500)$/,
    },
    character: {
      host: 'https://shikimori.one',
      prefix: (size) => `/system/characters/${size}`,
      sizes: /^(original|preview|x96|x250|x500)$/,
    },
    screenshot: {
      host: 'https://shikimori.one',
      prefix: (size) => `/system/screenshots/${size}`,
      sizes: /^(original|preview|x96|x250|x500)$/,
    },
  },
  tmdb: {
    backdrop: {
      host: 'https://image.tmdb.org',
      prefix: (size) => `/t/p/${size}`,
      sizes: /^(w342|w500|w780|w1280|original)$/,
    },
  },
  kp: {
    poster: {
      host: 'https://st.kp.yandex.net',
      prefix: () => '/images/film_big',
      sizes: /^big$/,
    },
  },
  kodik: {
    still: {
      host: 'https://i.kodikres.com',
      prefix: (size) => `/screenshots/seria/${size}`,
      sizes: /^\d+$/,
    },
  },
  tenrai: {
    character: {
      host: 'https://cdn.myanimelist.net',
      prefix: (size) => `/images/characters/${size}`,
      sizes: /^\d{1,3}$/,
    },
    voiceactor: {
      host: 'https://cdn.myanimelist.net',
      prefix: (size) => `/images/voiceactors/${size}`,
      sizes: /^\d{1,3}$/,
    },
  },
};

const DEFAULTS: Record<string, string> = {
  yani: 'full',
  shikimori: 'original',
  tmdb: 'w1280',
  kp: 'big',
  tenrai: '4',
};

async function remoteImageResponse(key: string): Promise<Response> {
  const target = decodeRemoteImage(key);
  if (target === null || !isRemoteImageHost(new URL(target).hostname)) {
    return new Response('not found', { status: 404 });
  }
  return upstreamImage(target);
}

async function upstreamImage(target: string): Promise<Response> {
  let response: Response;
  try {
    response = await fetch(target, {
      headers: { 'User-Agent': 'NeoWatch/5.0', Accept: 'image/avif,image/webp,image/*' },
      signal: AbortSignal.timeout(8_000),
    });
  } catch {
    return new Response('upstream error', { status: 502 });
  }
  if (!response.ok) return new Response('upstream error', { status: 502 });
  const length = Number(response.headers.get('content-length') ?? 0);
  if (Number.isFinite(length) && length > 8 * 1024 * 1024) {
    return new Response('image too large', { status: 413 });
  }
  const bytes = await response.arrayBuffer();
  if (bytes.byteLength > 8 * 1024 * 1024) {
    return new Response('image too large', { status: 413 });
  }
  return new Response(bytes, {
    headers: {
      'Content-Type': response.headers.get('content-type') ?? 'image/jpeg',
      'Cache-Control': 'public, max-age=31536000, immutable',
      'X-Content-Type-Options': 'nosniff',
    },
  });
}

export async function imageResponse(c: Context): Promise<Response> {
  const provider = c.req.param('provider') ?? '';
  const type = c.req.param('type') ?? '';
  const key = c.req.param('key') ?? '';
  const size = c.req.param('size') ?? DEFAULTS[provider];

  if (provider === 'remote' && type === 'image') return remoteImageResponse(key);

  const upstream = UPSTREAMS[provider]?.[type];
  if (
    upstream === undefined ||
    size === undefined ||
    !upstream.sizes.test(size) ||
    !KEY.test(key)
  ) {
    return c.text('not found', 404);
  }

  const target = `${upstream.host}${upstream.prefix(size)}/${key}`;
  return upstreamImage(target);
}
