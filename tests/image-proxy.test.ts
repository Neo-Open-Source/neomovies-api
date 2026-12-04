import { describe, expect, it } from 'vitest';
import { proxyImage } from '../src/core/image-proxy';

describe('proxyImage', () => {
  it('maps YummyTV posters to a provider route', () => {
    expect(proxyImage('https://static.yani.tv/posters/full/1636968219.jpg')).toEqual({
      url: '/image/yani/poster/full/1636968219.jpg',
      original: 'https://static.yani.tv/posters/full/1636968219.jpg',
    });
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

  it('keeps unknown hosts as-is and returns null for empty values', () => {
    const unknown = 'https://example.com/image.jpg';
    expect(proxyImage(unknown)).toEqual({ url: unknown, original: unknown });
    expect(proxyImage(null)).toBeNull();
  });
});
