import { describe, expect, it } from 'vitest';
import { safeReturnTo } from '#/lib/auth/return-to';

describe('safeReturnTo', () => {
  it.each([
    '/',
    '/projects/acme',
    '/projects/acme?tab=issues#top',
    '/login?returnTo=%2F',
    '/_authed',
  ])('accepts same-origin path %s', (raw) => {
    expect(safeReturnTo(raw)).toBe(raw);
  });

  it.each([
    'https://evil.example/steal',
    'http://evil.example/steal',
    '//evil.example/steal',
    '/\\evil.example/steal',
    '\\evil.example',
    'javascript:alert(1)',
    'projects/acme',
    'evil.example',
    '',
    '/line\nbreak',
    '/carriage\rreturn',
    '/tab\there',
    '/null\u0000byte',
  ])('rejects unsafe value %j', (raw) => {
    expect(safeReturnTo(raw)).toBe('/');
  });

  it('returns the supplied fallback for null and unsafe input', () => {
    expect(safeReturnTo(null, '/projects')).toBe('/projects');
    expect(safeReturnTo(undefined, '/projects')).toBe('/projects');
    expect(safeReturnTo('https://evil.example', '/projects')).toBe('/projects');
  });
});
