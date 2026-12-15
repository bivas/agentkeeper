import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import {
  getPreference,
  removePreference,
  setPreference,
} from '../../src/lib/storage/preferences';

describe('preferences', () => {
  beforeEach(() => {
    localStorage.clear();
  });

  afterEach(() => {
    localStorage.clear();
    vi.restoreAllMocks();
  });

  it('round-trips a stored preference value', () => {
    setPreference('sess-refresh', 15000);

    expect(getPreference('sess-refresh', 5000)).toBe(15000);
  });

  it('returns the fallback when a key is missing', () => {
    expect(getPreference('missing-key', { views: [] })).toEqual({ views: [] });
  });

  it('returns the fallback when stored JSON is corrupt', () => {
    localStorage.setItem('ak-corrupt-key', '{not-json');

    expect(getPreference('corrupt-key', 'fallback')).toBe('fallback');
  });

  it('swallows localStorage write errors without throwing', () => {
    // jsdom ignores own-property overrides on Storage instances; spy on the prototype.
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('QuotaExceeded');
    });
    const warnSpy = vi.spyOn(console, 'warn').mockImplementation(() => {});

    expect(() => setPreference('quota-key', { ok: true })).not.toThrow();
    expect(getPreference('quota-key', null)).toBeNull();
    expect(warnSpy).toHaveBeenCalled();

    removePreference('quota-key');
  });
});
