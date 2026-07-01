import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { Notifications } from '@mantine/notifications';
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createMemoryRouter, RouterProvider } from 'react-router-dom';
import { SWRConfig } from 'swr';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { ClientDetailRoute } from '../../../src/features/users/ClientDetailRoute';

const CLIENT_ID = '550e8400-e29b-41d4-a716-446655440000';
const EXISTING_KEY_ID = '6ba7b812-9dad-11d1-80b4-00c04fd430c8';
const NEW_KEY_ID = '6ba7b813-9dad-11d1-80b4-00c04fd430c8';
const RAW_API_KEY = 'ak_live_one_time_secret_value_xyz';
const RAW_CREDENTIAL_SECRET = 'cred_one_time_secret_value_abc';

const CLIENT_DETAIL_EMPTY_KEYS = {
  client: {
    id: CLIENT_ID,
    displayName: 'Acme Corp',
    status: 'active' as const,
    metadata: {},
    createdAt: '2025-01-15T10:00:00Z',
    updatedAt: '2025-06-01T12:00:00Z',
  },
  roles: [],
  pathRules: [],
  apiKeys: [],
  activeSessionCount: 0,
  activeSessionCountCapped: false,
};

const CLIENT_DETAIL_WITH_KEY = {
  ...CLIENT_DETAIL_EMPTY_KEYS,
  apiKeys: [
    {
      id: EXISTING_KEY_ID,
      clientId: CLIENT_ID,
      keyPrefix: 'ak_live_',
      status: 'active',
      createdAt: '2025-02-03T08:00:00Z',
    },
  ],
};

function jsonResponse(body: unknown, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.resolve(body),
  } as Response;
}

function noBodyResponse(status: number): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.reject(new Error('no body')),
  } as Response;
}

function cacheContainsSecret(cache: Map<unknown, unknown>, secret: string): boolean {
  for (const value of cache.values()) {
    if (JSON.stringify(value).includes(secret)) {
      return true;
    }
  }

  return false;
}

function localStorageContainsSecret(secret: string): boolean {
  for (let index = 0; index < localStorage.length; index += 1) {
    const key = localStorage.key(index);
    if (!key) {
      continue;
    }

    const value = localStorage.getItem(key);
    if (value?.includes(secret)) {
      return true;
    }
  }

  return false;
}

function consoleCallsContainSecret(
  calls: unknown[][],
  secret: string,
): boolean {
  return calls.some((call) => JSON.stringify(call).includes(secret));
}

function renderDetail(cache: Map<unknown, unknown>, initialEntry = `/users/${CLIENT_ID}`) {
  const router = createMemoryRouter(
    [{ path: '/users/:clientId', element: <ClientDetailRoute /> }],
    { initialEntries: [initialEntry] },
  );

  return render(
    <MantineProvider>
      <Notifications />
      <SWRConfig value={{ provider: () => cache, dedupingInterval: 0 }}>
        <RouterProvider router={router} />
      </SWRConfig>
    </MantineProvider>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  localStorage.clear();
});

describe('Secrets (US4)', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn());
  });

  it('creates an API key, reveals it once, then clears it from cache, storage, and console', async () => {
    const user = userEvent.setup();
    const cache = new Map<unknown, unknown>();
    const consoleErrorSpy = vi.spyOn(console, 'error').mockImplementation(() => {});
    const consoleLogSpy = vi.spyOn(console, 'log').mockImplementation(() => {});

    const fetchMock = vi.mocked(fetch);
    let detailFetchCount = 0;

    fetchMock.mockImplementation(async (input, init) => {
      const url = String(input);
      const method = init?.method ?? 'GET';

      if (url === `/api/users/${CLIENT_ID}` && method === 'GET') {
        detailFetchCount += 1;
        return jsonResponse(
          detailFetchCount === 1 ? CLIENT_DETAIL_EMPTY_KEYS : CLIENT_DETAIL_WITH_KEY,
        );
      }

      if (url === `/api/users/${CLIENT_ID}/api-keys` && method === 'POST') {
        return jsonResponse(
          {
            id: NEW_KEY_ID,
            clientId: CLIENT_ID,
            key: RAW_API_KEY,
            keyPrefix: 'ak_live_',
            status: 'active',
            createdAt: '2025-07-01T10:00:00Z',
          },
          201,
        );
      }

      throw new Error(`Unexpected fetch: ${method} ${url}`);
    });

    renderDetail(cache);

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Acme Corp' })).toBeInTheDocument();
    });

    await user.click(screen.getByRole('tab', { name: 'API Keys' }));
    await user.click(screen.getByRole('button', { name: /create api key/i }));

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(RAW_API_KEY)).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: /^done$/i })).toBeDisabled();

    await user.click(within(dialog).getByRole('checkbox', { name: /i have saved this key/i }));
    await user.click(within(dialog).getByRole('button', { name: /^done$/i }));

    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });

    expect(screen.queryByText(RAW_API_KEY)).not.toBeInTheDocument();
    expect(cacheContainsSecret(cache, RAW_API_KEY)).toBe(false);
    expect(localStorageContainsSecret(RAW_API_KEY)).toBe(false);
    expect(consoleCallsContainSecret(consoleErrorSpy.mock.calls, RAW_API_KEY)).toBe(false);
    expect(consoleCallsContainSecret(consoleLogSpy.mock.calls, RAW_API_KEY)).toBe(false);

    await waitFor(() => {
      expect(screen.getByText('ak_live_')).toBeInTheDocument();
    });

    expect(screen.getByText(EXISTING_KEY_ID)).toBeInTheDocument();
    expect(screen.queryByText(RAW_API_KEY)).not.toBeInTheDocument();
  });

  it('creates a credential with the same one-time reveal flow', async () => {
    const user = userEvent.setup();
    const cache = new Map<unknown, unknown>();

    vi.mocked(fetch).mockImplementation(async (input, init) => {
      const url = String(input);
      const method = init?.method ?? 'GET';

      if (url === `/api/users/${CLIENT_ID}` && method === 'GET') {
        return jsonResponse(CLIENT_DETAIL_EMPTY_KEYS);
      }

      if (url === `/api/users/${CLIENT_ID}/credentials` && method === 'POST') {
        return jsonResponse(
          {
            credentialId: '6ba7b814-9dad-11d1-80b4-00c04fd430c8',
            clientId: CLIENT_ID,
            secret: RAW_CREDENTIAL_SECRET,
            createdAt: '2025-07-01T10:00:00Z',
          },
          201,
        );
      }

      throw new Error(`Unexpected fetch: ${method} ${url}`);
    });

    renderDetail(cache);

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Acme Corp' })).toBeInTheDocument();
    });

    await user.click(screen.getByRole('tab', { name: 'Credentials' }));
    await user.click(screen.getByRole('button', { name: /create credential/i }));

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(RAW_CREDENTIAL_SECRET)).toBeInTheDocument();

    await user.click(within(dialog).getByRole('checkbox', { name: /i have saved this secret/i }));
    await user.click(within(dialog).getByRole('button', { name: /^done$/i }));

    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });

    expect(screen.queryByText(RAW_CREDENTIAL_SECRET)).not.toBeInTheDocument();
    expect(cacheContainsSecret(cache, RAW_CREDENTIAL_SECRET)).toBe(false);
    expect(localStorageContainsSecret(RAW_CREDENTIAL_SECRET)).toBe(false);
  });

  it('revokes an API key and removes its row', async () => {
    const user = userEvent.setup();
    const cache = new Map<unknown, unknown>();

    const fetchMock = vi.mocked(fetch);
    let detailHasKey = true;

    fetchMock.mockImplementation(async (input, init) => {
      const url = String(input);
      const method = init?.method ?? 'GET';

      if (url === `/api/users/${CLIENT_ID}` && method === 'GET') {
        return jsonResponse(
          detailHasKey ? CLIENT_DETAIL_WITH_KEY : CLIENT_DETAIL_EMPTY_KEYS,
        );
      }

      if (
        url === `/api/users/${CLIENT_ID}/api-keys/${EXISTING_KEY_ID}` &&
        method === 'DELETE'
      ) {
        detailHasKey = false;
        return noBodyResponse(204);
      }

      throw new Error(`Unexpected fetch: ${method} ${url}`);
    });

    renderDetail(cache);

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Acme Corp' })).toBeInTheDocument();
    });

    await user.click(screen.getByRole('tab', { name: 'API Keys' }));
    expect(screen.getByText(EXISTING_KEY_ID)).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: /revoke/i }));

    const confirmDialog = await screen.findByRole('dialog', { name: /revoke api key/i });
    await user.click(within(confirmDialog).getByRole('button', { name: /^revoke$/i }));

    await waitFor(() => {
      expect(screen.getByTestId('api-keys-empty-state')).toBeInTheDocument();
    });

    expect(screen.queryByText(EXISTING_KEY_ID)).not.toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledWith(
      `/api/users/${CLIENT_ID}/api-keys/${EXISTING_KEY_ID}`,
      { method: 'DELETE' },
    );
  });
});
