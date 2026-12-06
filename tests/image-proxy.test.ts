import { describe, expect, it } from 'vitest';
import { proxyImage } from '../src/core/image-proxy';

describe('proxyImage', () => {
  it('maps YummyTV posters to a provider route', () => {
    expect(proxyImage('https://static.yani.tv/posters/full/1636968219.jpg')).toEqual({
      url: '/image/yani/poster/full/1636968219.jpg',
      original: '/image/yani/poster/full/1636968219.jpg',
    });
    expect(proxyImage('https://image.tmdb.org/t/p/w500/abc.jpg')).toEqual({
      url: '/image/tmdb/backdrop/w500/abc.jpg',
      original: '/image/tmdb/backdrop/original/abc.jpg',
    });
  });

  it('routes allowlisted hosts outside the provider map through the generic proxy', () => {
    const yandex = 'https://cdnrrviubnyuntopbez5.svc.cdn.yandex.net/poster/1.jpg';
    const proxied = proxyImage(yandex);
    expect(proxied?.url).toBe(proxied?.original);
    expect(proxied?.url.startsWith('/image/remote/image/')).toBe(true);
  });

  it('maps Shikimori posters and characters', () => {
    expect(proxyImage('https://shikimori.rip/system/animes/original/42.jpg')?.url).toBe(
      '/image/shikimori/anime/original/42.jpg',
    );
    expect(proxyImage('https://shikimori.one/system/characters/original/7.jpg')?.url).toBe(
      '/image/shikimori/character/original/7.jpg',
    );
  });

  it('maps TMDB backdrops, kinopoisk posters and MyAnimeList portraits', () => {
    expect(proxyImage('https://image.tmdb.org/t/p/w1280/abc.jpg')?.url).toBe(
      '/image/tmdb/backdrop/w1280/abc.jpg',
    );
    expect(proxyImage('https://st.kp.yandex.net/images/film_big/435.jpg')?.url).toBe(
      '/image/kp/poster/435.jpg',
    );
    expect(proxyImage('https://cdn.myanimelist.net/images/characters/4/123.jpg')?.url).toBe(
      '/image/tenrai/character/4/123.jpg',
    );
    expect(proxyImage('https://cdn.myanimelist.net/images/voiceactors/1/9.jpg')?.url).toBe(
      '/image/tenrai/voiceactor/1/9.jpg',
    );
    expect(proxyImage('https://i.kodikres.com/screenshots/seria/1674327/2.jpg')?.url).toBe(
      '/image/kodik/still/1674327/2.jpg',
    );
  });

  it('drops hosts we cannot proxy and returns null for empty values', () => {
    expect(proxyImage('https://example.com/image.jpg')).toBeNull();
    expect(proxyImage(null)).toBeNull();
  });
});
