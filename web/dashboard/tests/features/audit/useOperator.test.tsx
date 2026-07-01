import { renderHook, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { SWRConfig } from 'swr';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { useOperator } from '../../../src/features/audit/hooks/useOperator';
import { getFetchUrl, jsonResponse, ME_URL } from './testUtils';

function wrapper({ children }: { children: ReactNode }) {
  return <SWRConfig value={{ provider: () => new Map(), dedupingInterval: 0 }}>{children}</SWRConfig>;
}

function stubMeResponse(responder: () => Response | Promise<Response>) {
  vi.mocked(fetch).mockImplementation(async (input: RequestInfo | URL) => {
    const url = new URL(getFetchUrl(input), 'http://localhost');
    if (url.pathname === ME_URL) {
      return responder();
    }
    return jsonResponse({ error: 'not found' }, 404);
  });
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('useOperator', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn());
  });

  it('requests apiBasePath + "/me" (not a separately-hardcoded literal)', async () => {
    stubMeResponse(() => jsonResponse({ name: 'Alice', email: 'alice@example.com' }));

    const { result } = renderHook(() => useOperator(), { wrapper });

    await waitFor(() => {
      expect(result.current.operatorScope).toBe('alice@example.com');
    });

    const call = vi.mocked(fetch).mock.calls[0]!;
    expect(new URL(getFetchUrl(call[0] as string), 'http://localhost').pathname).toBe('/api/me');
  });

  it('scopes by email when present', async () => {
    stubMeResponse(() => jsonResponse({ name: 'Bob', email: 'bob@example.com' }));

    const { result } = renderHook(() => useOperator(), { wrapper });

    await waitFor(() => {
      expect(result.current.operatorScope).toBe('bob@example.com');
    });
    expect(result.current.error).toBeUndefined();
  });

  it('falls back to name when email is empty', async () => {
    stubMeResponse(() => jsonResponse({ name: 'Carol', email: '' }));

    const { result } = renderHook(() => useOperator(), { wrapper });

    await waitFor(() => {
      expect(result.current.operatorScope).toBe('Carol');
    });
  });

  it('falls back to "anonymous" when both email and name are empty', async () => {
    stubMeResponse(() => jsonResponse({ name: '', email: '' }));

    const { result } = renderHook(() => useOperator(), { wrapper });

    await waitFor(() => {
      expect(result.current.isLoading).toBe(false);
    });
    expect(result.current.operatorScope).toBe('anonymous');
  });

  it('exposes the fetch error and still falls back to "anonymous" on a failed identity lookup', async () => {
    stubMeResponse(() => jsonResponse({ error: 'unauthorized' }, 401));

    const { result } = renderHook(() => useOperator(), { wrapper });

    await waitFor(() => {
      expect(result.current.error).toBeDefined();
    });
    expect(result.current.operatorScope).toBe('anonymous');
    expect(result.current.error?.message).toMatch(/401/);
  });
});
