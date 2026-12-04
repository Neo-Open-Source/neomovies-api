export type ProxyImage = { url: string; original: string };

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

export function proxyImage(raw: string | null | undefined): ProxyImage | null {
  if (raw === null || raw === undefined || raw === '') return null;
  const original = raw;
  let url: URL;
  try {
    url = new URL(raw);
  } catch {
    return { url: original, original };
  }

  const parts = url.pathname.split('/').filter((part) => part !== '');
  const key = segment(parts[parts.length - 1]);
  if (key === null) return { url: original, original };

  if (url.hostname === 'static.yani.tv' || url.hostname === 'api.yani.tv') {
    const index = parts.indexOf('posters');
    const imageSize = size(parts[index + 1]);
    if (index >= 0 && imageSize !== null)
      return { url: path('yani', 'poster', imageSize, key), original };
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
      return { url: path('shikimori', type, imageSize, key), original };
  }

  if (url.hostname === 'image.tmdb.org') {
    const index = parts.indexOf('p');
    const imageSize = size(parts[index + 1]);
    if (index > 0 && parts[index - 1] === 't' && imageSize !== null)
      return { url: path('tmdb', 'backdrop', imageSize, key), original };
  }

  if (url.hostname === 'st.kp.yandex.net') {
    if (parts.includes('film_big') && key.endsWith('.jpg'))
      return { url: path('kp', 'poster', null, key), original };
  }

  if (url.hostname === 'i.kodikres.com') {
    const index = parts.indexOf('seria');
    const folder = size(parts[index + 1]);
    if (index >= 0 && folder !== null)
      return { url: path('kodik', 'still', folder, key), original };
  }

  if (url.hostname === 'cdn.myanimelist.net') {
    const index = parts.indexOf('images');
    const entity = parts[index + 1];
    const imageSize = size(parts[index + 2]);
    const type =
      entity === 'characters' ? 'character' : entity === 'voiceactors' ? 'voiceactor' : null;
    if (index >= 0 && type !== null && imageSize !== null)
      return { url: path('tenrai', type, imageSize, key), original };
  }

  return { url: original, original };
}
