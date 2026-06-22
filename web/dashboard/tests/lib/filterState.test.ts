import { renderHook, act } from '@testing-library/react';
import { createElement, type ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it } from 'vitest';
import { z } from 'zod';

import {
  parseFilters,
  serializeFilters,
  useFilterState,
} from '../../src/lib/url/filterState';

const FilterSchema = z.object({
  search: z.string(),
  page: z.coerce.number(),
  active: z
    .enum(['true', 'false'])
    .transform((value) => value === 'true'),
});

type Filters = z.infer<typeof FilterSchema>;

const defaults: Filters = {
  search: '',
  page: 1,
  active: false,
};

function createRouterWrapper(initialEntries = ['/']) {
  return function Wrapper({ children }: { children: ReactNode }) {
    return createElement(MemoryRouter, { initialEntries }, children);
  };
}

describe('serializeFilters / parseFilters', () => {
  it('round-trips non-default filter values', () => {
    const filters: Filters = {
      search: 'alice',
      page: 3,
      active: true,
    };

    const params = serializeFilters(filters, defaults);
    const parsed = parseFilters(params, FilterSchema, defaults);

    expect(parsed).toEqual(filters);
  });

  it('omits default and empty values from the query string', () => {
    const params = serializeFilters(defaults, defaults);

    expect(params.toString()).toBe('');
    expect(params.has('search')).toBe(false);
    expect(params.has('page')).toBe(false);
    expect(params.has('active')).toBe(false);
  });

  it('restores defaults when params are absent from the query string', () => {
    const params = new URLSearchParams('search=bob');

    const parsed = parseFilters(params, FilterSchema, defaults);

    expect(parsed).toEqual({
      search: 'bob',
      page: 1,
      active: false,
    });
  });

  it('returns defaults for malformed or unexpected URL params', () => {
    const params = new URLSearchParams('search=ok&page=not-a-number&active=maybe');

    const parsed = parseFilters(params, FilterSchema, defaults);

    expect(parsed).toEqual({
      search: 'ok',
      page: 1,
      active: false,
    });
  });
});

describe('useFilterState', () => {
  it('reads filters from the URL and writes updates back', () => {
    const { result } = renderHook(() => useFilterState(FilterSchema, defaults), {
      wrapper: createRouterWrapper(['/?search=charlie&page=2']),
    });

    expect(result.current[0]).toEqual({
      search: 'charlie',
      page: 2,
      active: false,
    });

    act(() => {
      result.current[1]({ active: true });
    });

    expect(result.current[0]).toEqual({
      search: 'charlie',
      page: 2,
      active: true,
    });
  });
});
