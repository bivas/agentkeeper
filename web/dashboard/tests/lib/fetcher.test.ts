import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { Notifications, notifications } from '@mantine/notifications';
import '@mantine/notifications/styles.css';
import { renderHook, waitFor } from '@testing-library/react';
import { createElement, type ReactNode } from 'react';
import { SWRConfig } from 'swr';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { ValidationError } from '../../src/lib/api/errors';
import { fetcher } from '../../src/lib/api/fetcher';
import { HealthSchema } from '../../src/lib/api/schemas.example';
import { useValidatedSWR } from '../../src/lib/api/useValidatedSWR';

const swrCallMock = vi.hoisted(() => vi.fn());

vi.mock('swr', async (importOriginal) => {
  const actual = await importOriginal<typeof import('swr')>();
  return {
    ...actual,
    default: (...args: Parameters<typeof actual.default>) => {
      swrCallMock(...args);
      return actual.default(...args);
    },
  };
});

const HEALTH_URL = '/api/health';

function createWrapper() {
  return function Wrapper({ children }: { children: ReactNode }) {
    return createElement(
      MantineProvider,
      null,
      createElement(Notifications),
      createElement(
        SWRConfig,
        { value: { provider: () => new Map(), dedupingInterval: 0 } },
        children,
      ),
    );
  };
}

function jsonResponse(body: unknown, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.resolve(body),
  } as Response;
}

describe('fetcher', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn());
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('returns parsed typed data for a valid payload', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse({ status: 'ok' }));

    const data = await fetcher(HEALTH_URL, HealthSchema);

    expect(data).toEqual({ status: 'ok' });
  });

  it('throws ValidationError and surfaces notification for invalid payload', async () => {
    const rawPayload = { status: 123 };
    vi.mocked(fetch).mockResolvedValue(jsonResponse(rawPayload));
    const showSpy = vi.spyOn(notifications, 'show');
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {});

    await expect(fetcher(HEALTH_URL, HealthSchema)).rejects.toBeInstanceOf(ValidationError);

    expect(showSpy).toHaveBeenCalledWith(
      expect.objectContaining({
        title: 'Validation Error',
        color: 'red',
      }),
    );
    expect(errorSpy).toHaveBeenCalledWith(rawPayload, expect.any(Array));
  });
});

describe('useValidatedSWR', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn());
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('returns parsed typed data for a valid payload', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse({ status: 'ok' }));

    const { result } = renderHook(() => useValidatedSWR(HEALTH_URL, HealthSchema), {
      wrapper: createWrapper(),
    });

    await waitFor(() => {
      expect(result.current.data).toEqual({ status: 'ok' });
    });
    expect(result.current.error).toBeUndefined();
  });

  it('sets error state and shows notification for invalid payload', async () => {
    const rawPayload = { status: 123 };
    vi.mocked(fetch).mockResolvedValue(jsonResponse(rawPayload));
    const showSpy = vi.spyOn(notifications, 'show');
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {});

    const { result } = renderHook(() => useValidatedSWR(HEALTH_URL, HealthSchema), {
      wrapper: createWrapper(),
    });

    await waitFor(() => {
      expect(result.current.error).toBeInstanceOf(ValidationError);
    });

    expect(result.current.data).toBeUndefined();
    expect(showSpy).toHaveBeenCalledWith(
      expect.objectContaining({
        title: 'Validation Error',
        color: 'red',
      }),
    );
    expect(errorSpy).toHaveBeenCalledWith(rawPayload, expect.any(Array));
  });

  it('forwards refreshInterval to SWR', () => {
    swrCallMock.mockClear();

    renderHook(() => useValidatedSWR(HEALTH_URL, HealthSchema, { refreshInterval: 5000 }), {
      wrapper: createWrapper(),
    });

    expect(swrCallMock).toHaveBeenCalledWith(
      HEALTH_URL,
      expect.any(Function),
      expect.objectContaining({ refreshInterval: 5000 }),
    );
  });

  it('does not fetch when key is null', async () => {
    renderHook(() => useValidatedSWR(null, HealthSchema), {
      wrapper: createWrapper(),
    });

    await waitFor(() => {
      expect(fetch).not.toHaveBeenCalled();
    });
  });
});
