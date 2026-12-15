import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { auditFilterDefaults } from '../../../src/features/audit/filters';
import {
  savedViewsStorageKey,
  useSavedViews,
} from '../../../src/features/audit/hooks/useSavedViews';
import { getPreference } from '../../../src/lib/storage/preferences';
import type { AuditFilter } from '../../../src/features/audit/schemas';

const SCOPE_A = 'alice@example.com';
const SCOPE_B = 'bob@example.com';

const CUSTOM_FILTERS: AuditFilter = {
  ...auditFilterDefaults,
  actor_type: 'agent',
  action: 'secret.read',
};

describe('useSavedViews', () => {
  beforeEach(() => {
    localStorage.clear();
  });

  afterEach(() => {
    localStorage.clear();
    vi.restoreAllMocks();
  });

  it('save→apply→rename→delete round-trips through the preferences helper', () => {
    const { result } = renderHook(() => useSavedViews(SCOPE_A));

    expect(result.current.views).toEqual([]);

    let saveResult: { error?: string } | undefined;
    act(() => {
      saveResult = result.current.save('My View', CUSTOM_FILTERS);
    });
    expect(saveResult).toEqual({});
    expect(result.current.views).toHaveLength(1);
    expect(result.current.views[0]?.name).toBe('My View');
    expect(result.current.views[0]?.filters).toEqual(CUSTOM_FILTERS);

    const storageKey = savedViewsStorageKey(SCOPE_A);
    const stored = getPreference(storageKey, []);
    expect(stored).toHaveLength(1);
    expect(localStorage.getItem(`ak-${storageKey}`)).toBeTruthy();

    const viewId = result.current.views[0]!.id;

    let appliedFilters: AuditFilter | undefined;
    act(() => {
      appliedFilters = result.current.apply(viewId);
    });
    expect(appliedFilters).toEqual(CUSTOM_FILTERS);

    let renameResult: { error?: string } | undefined;
    act(() => {
      renameResult = result.current.rename(viewId, 'Renamed View');
    });
    expect(renameResult).toEqual({});
    expect(result.current.views[0]?.name).toBe('Renamed View');
    expect(result.current.views[0]?.filters).toEqual(CUSTOM_FILTERS);

    act(() => {
      result.current.delete(viewId);
    });
    expect(result.current.views).toEqual([]);
    expect(getPreference(storageKey, [])).toEqual([]);
  });

  it('rejects saving under an existing name with a clear message', () => {
    const { result } = renderHook(() => useSavedViews(SCOPE_A));

    act(() => {
      result.current.save('Duplicate', CUSTOM_FILTERS);
    });

    let saveResult: { error?: string } | undefined;
    act(() => {
      saveResult = result.current.save('Duplicate', {
        ...auditFilterDefaults,
        action: 'other.action',
      });
    });
    expect(saveResult?.error).toMatch(/already exists/i);
    expect(result.current.views).toHaveLength(1);
  });

  it('does not show another operatorScope views', () => {
    const { result: resultA } = renderHook(() => useSavedViews(SCOPE_A));
    const { result: resultB } = renderHook(() => useSavedViews(SCOPE_B));

    act(() => {
      resultA.current.save('Alice View', CUSTOM_FILTERS);
    });

    expect(resultA.current.views).toHaveLength(1);
    expect(resultB.current.views).toHaveLength(0);
    expect(getPreference(savedViewsStorageKey(SCOPE_B), [])).toEqual([]);
  });

  it('degrades gracefully when localStorage throws — no crash, empty view list', () => {
    // jsdom ignores own-property overrides on Storage instances; spy on the prototype.
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('SecurityError');
    });
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('SecurityError');
    });

    const { result } = renderHook(() => useSavedViews(SCOPE_A));

    expect(result.current.views).toEqual([]);

    expect(() => {
      act(() => {
        result.current.save('Should Fail', CUSTOM_FILTERS);
      });
    }).not.toThrow();
    expect(result.current.views).toEqual([]);
  });
});
