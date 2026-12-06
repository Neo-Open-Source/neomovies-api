export type ProxyImage = { url: string; original: string };

const REMOTE_HOSTS: readonly string[] = [
  'cdnrrviubnyuntopbez5.svc.cdn.yandex.net',
  'avatars.mds.yandex.net',
  'st.kp.yandex.net',
  'image.openmoviedb.com',
  'kinopoiskapiunofficial.tech',
  'cdn.myanimelist.net',
  'shikimori.net',
  'shikimori.one',
  'shikimori.rip',
  'i.kodikres.com',
  'image.tmdb.org',
  'static.yani.tv',
];

export function isRemoteImageHost(host: string): boolean {
  return REMOTE_HOSTS.includes(host) || host.endsWith('.svc.cdn.yandex.net');
}

export function encodeRemoteImage(target: string): string {
  const bytes = new TextEncoder().encode(target);
  let binary = '';
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary).replaceAll('+', '-').replaceAll('/', '_').replace(/=+$/, '');
}

export function decodeRemoteImage(key: string): string | null {
  if (!/^[A-Za-z0-9_-]+$/.test(key)) return null;
  try {
    const base = key.replaceAll('-', '+').replaceAll('_', '/');
    const binary = atob(base + '='.repeat((4 - (base.length % 4)) % 4));
    const bytes = Uint8Array.from(binary, (char) => char.charCodeAt(0));
    const target = new TextDecoder().decode(bytes);
    const url = new URL(target);
    return url.protocol === 'https:' ? url.toString() : null;
  } catch {
    return null;
  }
}

function remoteImage(raw: string): ProxyImage | null {
  let url: URL;
  try {
    url = new URL(raw);
  } catch {
    return null;
  }
  if (url.protocol !== 'https:' || !isRemoteImageHost(url.hostname)) return null;
  const proxied = `/image/remote/image/${encodeRemoteImage(url.toString())}`;
  return { url: proxied, original: proxied };
}

const KEY = /^[A-Za-z0-9._-]+$/;
const SIZE = /^[A-Za-z0-9_-]+$/;

function segment(value: string | undefined): string | null {
  if (value === undefined || !KEY.test(value)) return null;
  return value;
}

function size(value: string | undefined): string | null {
  if (value === undefined || !SIZE.test(value)) return null;
  return value;
}

function path(provider: string, type: string, imageSize: string | null, key: string): string {
  return imageSize === null
    ? `/image/${provider}/${type}/${key}`
    : `/image/${provider}/${type}/${imageSize}/${key}`;
}

const FULL_SIZE: Record<string, string> = {
  shikimori: 'original',
  tmdb: 'original',
  yani: 'full',
};

function proxied(
  provider: string,
  type: string,
  imageSize: string | null,
  key: string,
): ProxyImage {
  const url = path(provider, type, imageSize, key);
  return { url, original: path(provider, type, FULL_SIZE[provider] ?? imageSize, key) };
}

export function proxyImage(raw: string | null | undefined): ProxyImage | null {
  if (raw === null || raw === undefined || raw === '') return null;
  if (raw.startsWith('/image/')) return { url: raw, original: raw };

  let url: URL;
  try {
    url = new URL(raw);
  } catch {
    return null;
  }

  const parts = url.pathname.split('/').filter((part) => part !== '');
  const key = segment(parts[parts.length - 1]);
  if (key === null) return null;

  if (url.hostname === 'static.yani.tv' || url.hostname === 'api.yani.tv') {
    const index = parts.indexOf('posters');
    const imageSize = size(parts[index + 1]);
    if (index >= 0 && imageSize !== null) return proxied('yani', 'poster', imageSize, key);
  }

  if (url.hostname === 'shikimori.rip' || url.hostname === 'shikimori.one') {
    const index = parts.indexOf('system');
    const entity = parts[index + 1];
    const imageSize = size(parts[index + 2]);
    const type =
      entity === 'animes'
        ? 'anime'
        : entity === 'characters'
          ? 'character'
          : entity === 'screenshots'
            ? 'screenshot'
            : null;
    if (index >= 0 && type !== null && imageSize !== null)
      return proxied('shikimori', type, imageSize, key);
  }

  if (url.hostname === 'image.tmdb.org') {
    const index = parts.indexOf('p');
    const imageSize = size(parts[index + 1]);
    if (index > 0 && parts[index - 1] === 't' && imageSize !== null)
      return proxied('tmdb', 'backdrop', imageSize, key);
  }

  if (url.hostname === 'st.kp.yandex.net') {
    if (parts.includes('film_big') && key.endsWith('.jpg'))
      return proxied('kp', 'poster', null, key);
  }

  if (url.hostname === 'i.kodikres.com') {
    const index = parts.indexOf('seria');
    const folder = size(parts[index + 1]);
    if (index >= 0 && folder !== null) return proxied('kodik', 'still', folder, key);
  }

  if (url.hostname === 'cdn.myanimelist.net') {
    const index = parts.indexOf('images');
    const entity = parts[index + 1];
    const imageSize = size(parts[index + 2]);
    const type =
      entity === 'characters' ? 'character' : entity === 'voiceactors' ? 'voiceactor' : null;
    if (index >= 0 && type !== null && imageSize !== null)
      return proxied('tenrai', type, imageSize, key);
  }

  return remoteImage(raw);
}
