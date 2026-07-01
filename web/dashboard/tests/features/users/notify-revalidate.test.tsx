import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { Notifications, notifications } from '@mantine/notifications';
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createMemoryRouter, RouterProvider } from 'react-router-dom';
import { SWRConfig } from 'swr';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { buildClientsUrl } from '../../../src/features/users/api';
import { ClientDetailRoute } from '../../../src/features/users/ClientDetailRoute';
import { clientListFilterDefaults } from '../../../src/features/users/filters';
import { UsersListRoute } from '../../../src/features/users/UsersListRoute';

const CLIENT_ID = '550e8400-e29b-41d4-a716-446655440000';
const NEW_CLIENT_ID = '550e8400-e29b-41d4-a716-446655440099';
const VIEWER_ROLE_ID = '6ba7b811-9dad-11d1-80b4-00c04fd430c8';
const EXISTING_KEY_ID = '6ba7b812-9dad-11d1-80b4-00c04fd430c8';
const NEW_KEY_ID = '6ba7b813-9dad-11d1-80b4-00c04fd430c8';
const RAW_API_KEY = 'ak_live_notify_revalidate_test_key';
const DISPLAY_NAME = 'Acme Corp';
const LIST_KEY = buildClientsUrl(clientListFilterDefaults);

const ROLES_CATALOG = {
  roles: [
    { id: '6ba7b810-9dad-11d1-80b4-00c04fd430c8', name: 'admin', createdAt: '2025-01-01T08:00:00Z' },
    { id: VIEWER_ROLE_ID, name: 'viewer', createdAt: '2025-01-02T08:00:00Z' },
  ],
};

const CLIENT_DETAIL_BASE = {
  client: {
    id: CLIENT_ID,
    displayName: DISPLAY_NAME,
    status: 'active' as const,
    metadata: {},
    createdAt: '2025-01-15T10:00:00Z',
    updatedAt: '2025-06-01T12:00:00Z',
  },
  roles: [],
  pathRules: [],
  apiKeys: [] as Array<{
    id: string;
    clientId: string;
    keyPrefix: string;
    status: string;
    createdAt: string;
  }>,
  activeSessionCount: 3,
  activeSessionCountCapped: false,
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

function renderApp(cache: Map<unknown, unknown>, initialEntry = '/users') {
  const router = createMemoryRouter(
    [
      { path: '/users', element: <UsersListRoute /> },
      { path: '/users/:clientId', element: <ClientDetailRoute /> },
    ],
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

function renderDetail(cache: Map<unknown, unknown>, initialEntry = `/users/${CLIENT_ID}`) {
  return renderApp(cache, initialEntry);
}

function countDetailGets(
  fetchMock: ReturnType<typeof vi.fn>,
  clientId = CLIENT_ID,
): number {
  return fetchMock.mock.calls.filter(
    ([url, init]) => String(url) === `/api/users/${clientId}` && (init?.method ?? 'GET') === 'GET',
  ).length;
}

function countListGets(fetchMock: ReturnType<typeof vi.fn>): number {
  return fetchMock.mock.calls.filter(
    ([url, init]) => String(url) === LIST_KEY && (init?.method ?? 'GET') === 'GET',
  ).length;
}

afterEach(() => {
  cleanup();
  notifications.clean();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('Notify and revalidate (US8)', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn());
  });

  it('register: one success notification and list revalidation', async () => {
    const showSpy = vi.spyOn(notifications, 'show');
    const user = userEvent.setup();
    const cache = new Map<unknown, unknown>();
    const fetchMock = vi.mocked(fetch);
    let listGetCount = 0;

    fetchMock.mockImplementation(async (input, init) => {
      const url = String(input);
      const method = init?.method ?? 'GET';

      if (url === LIST_KEY && method === 'GET') {
        listGetCount += 1;
        return jsonResponse({ clients: [], nextCursor: '' });
      }

      if (url === '/api/users' && method === 'POST') {
        return jsonResponse(
          {
            id: NEW_CLIENT_ID,
            displayName: 'New Client',
            status: 'active',
            metadata: {},
            createdAt: '2025-07-01T10:00:00Z',
            updatedAt: '2025-07-01T10:00:00Z',
          },
          201,
        );
      }

      if (url === `/api/users/${NEW_CLIENT_ID}` && method === 'GET') {
        return jsonResponse({
          ...CLIENT_DETAIL_BASE,
          client: {
            ...CLIENT_DETAIL_BASE.client,
            id: NEW_CLIENT_ID,
            displayName: 'New Client',
          },
        });
      }

      throw new Error(`Unexpected fetch: ${method} ${url}`);
    });

    renderApp(cache);

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Users' })).toBeInTheDocument();
    });

    const listGetsBefore = listGetCount;

    await user.click(screen.getByRole('button', { name: /^register$/i }));

    const registerDialog = await screen.findByRole('dialog');
    await user.type(within(registerDialog).getByLabelText(/display name/i), 'New Client');
    await user.click(within(registerDialog).getByRole('button', { name: /^register$/i }));

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'New Client' })).toBeInTheDocument();
    });

    expect(showSpy).toHaveBeenCalledTimes(1);
    expect(showSpy).toHaveBeenCalledWith(
      expect.objectContaining({ message: 'Client registered', color: 'green' }),
    );
    expect(listGetCount).toBeGreaterThan(listGetsBefore);
  });

  it('assign role: one success notification and detail revalidation', async () => {
    const showSpy = vi.spyOn(notifications, 'show');
    const user = userEvent.setup();
    const cache = new Map<unknown, unknown>();
    const fetchMock = vi.mocked(fetch);
    let clientHasViewer = false;

    fetchMock.mockImplementation(async (input, init) => {
      const url = String(input);
      const method = init?.method ?? 'GET';

      if (url === `/api/users/${CLIENT_ID}` && method === 'GET') {
        const roles = clientHasViewer
          ? [{ id: VIEWER_ROLE_ID, name: 'viewer', createdAt: '2025-07-01T10:00:00Z' }]
          : [];

        return jsonResponse({ ...CLIENT_DETAIL_BASE, roles });
      }

      if (url === '/api/roles' && method === 'GET') {
        return jsonResponse(ROLES_CATALOG);
      }

      if (url === `/api/users/${CLIENT_ID}/roles` && method === 'POST') {
        clientHasViewer = true;
        return jsonResponse({
          clientId: CLIENT_ID,
          roleId: VIEWER_ROLE_ID,
          roleName: 'viewer',
          assignedAt: '2025-07-01T10:00:00Z',
        });
      }

      throw new Error(`Unexpected fetch: ${method} ${url}`);
    });

    renderDetail(cache);

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: DISPLAY_NAME })).toBeInTheDocument();
    });

    const detailGetsBefore = countDetailGets(fetchMock);

    await user.click(screen.getByRole('tab', { name: 'Roles' }));
    await user.selectOptions(screen.getByLabelText('Assign role'), VIEWER_ROLE_ID);
    await user.click(screen.getByRole('button', { name: /^assign role$/i }));

    await waitFor(() => {
      const panel = screen.getByRole('tabpanel');
      expect(within(panel).getByRole('cell', { name: 'viewer' })).toBeInTheDocument();
    });

    expect(showSpy).toHaveBeenCalledTimes(1);
    expect(showSpy).toHaveBeenCalledWith(
      expect.objectContaining({ message: 'Role assigned', color: 'green' }),
    );
    expect(countDetailGets(fetchMock)).toBeGreaterThan(detailGetsBefore);
  });

  it('create API key: one success notification and detail revalidation', async () => {
    const showSpy = vi.spyOn(notifications, 'show');
    const user = userEvent.setup();
    const cache = new Map<unknown, unknown>();
    const fetchMock = vi.mocked(fetch);
    let detailHasKey = false;

    fetchMock.mockImplementation(async (input, init) => {
      const url = String(input);
      const method = init?.method ?? 'GET';

      if (url === `/api/users/${CLIENT_ID}` && method === 'GET') {
        const apiKeys = detailHasKey
          ? [
              {
                id: NEW_KEY_ID,
                clientId: CLIENT_ID,
                keyPrefix: 'ak_live_',
                status: 'active',
                createdAt: '2025-07-01T10:00:00Z',
              },
            ]
          : [];

        return jsonResponse({ ...CLIENT_DETAIL_BASE, apiKeys });
      }

      if (url === `/api/users/${CLIENT_ID}/api-keys` && method === 'POST') {
        detailHasKey = true;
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
      expect(screen.getByRole('heading', { name: DISPLAY_NAME })).toBeInTheDocument();
    });

    const detailGetsBefore = countDetailGets(fetchMock);

    await user.click(screen.getByRole('tab', { name: 'API Keys' }));
    await user.click(screen.getByRole('button', { name: /create api key/i }));

    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('checkbox', { name: /i have saved this key/i }));
    await user.click(within(dialog).getByRole('button', { name: /^done$/i }));

    await waitFor(() => {
      expect(screen.getByText(NEW_KEY_ID)).toBeInTheDocument();
    });

    expect(showSpy).toHaveBeenCalledTimes(1);
    expect(showSpy).toHaveBeenCalledWith(
      expect.objectContaining({ message: 'API key created', color: 'green' }),
    );
    expect(countDetailGets(fetchMock)).toBeGreaterThan(detailGetsBefore);
    expect(screen.queryByText(RAW_API_KEY)).not.toBeInTheDocument();
  });

  it('revoke all sessions: one success notification and detail revalidation', async () => {
    const showSpy = vi.spyOn(notifications, 'show');
    const user = userEvent.setup();
    const cache = new Map<unknown, unknown>();
    const fetchMock = vi.mocked(fetch);
    let activeSessionCount = CLIENT_DETAIL_BASE.activeSessionCount;

    fetchMock.mockImplementation(async (input, init) => {
      const url = String(input);
      const method = init?.method ?? 'GET';

      if (url === `/api/users/${CLIENT_ID}` && method === 'GET') {
        return jsonResponse({ ...CLIENT_DETAIL_BASE, activeSessionCount });
      }

      if (url === `/api/users/${CLIENT_ID}/sessions/revoke-all` && method === 'POST') {
        activeSessionCount = 0;
        return jsonResponse({ clientId: CLIENT_ID, revokedCount: 3 });
      }

      throw new Error(`Unexpected fetch: ${method} ${url}`);
    });

    renderDetail(cache);

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: DISPLAY_NAME })).toBeInTheDocument();
    });

    const detailGetsBefore = countDetailGets(fetchMock);

    await user.click(screen.getByRole('tab', { name: 'Sessions' }));
    await user.click(screen.getByRole('button', { name: /revoke all/i }));

    const dialog = await screen.findByRole('dialog', { name: /revoke all sessions/i });
    await user.type(within(dialog).getByRole('textbox'), 'REVOKE');
    await user.click(within(dialog).getByRole('button', { name: /^revoke all$/i }));

    await waitFor(() => {
      expect(screen.getByText(/revoked 3 session/i)).toBeInTheDocument();
    });

    expect(showSpy).toHaveBeenCalledTimes(1);
    expect(showSpy).toHaveBeenCalledWith(
      expect.objectContaining({ color: 'green' }),
    );
    expect(countDetailGets(fetchMock)).toBeGreaterThan(detailGetsBefore);
    expect(screen.getByTestId('sessions-empty-state')).toBeInTheDocument();
  });

  it('delete client: one success notification and list revalidation', async () => {
    const showSpy = vi.spyOn(notifications, 'show');
    const user = userEvent.setup();
    const cache = new Map<unknown, unknown>();
    const fetchMock = vi.mocked(fetch);
    let listIncludesClient = true;
    let listGetCount = 0;

    fetchMock.mockImplementation(async (input, init) => {
      const url = String(input);
      const method = init?.method ?? 'GET';

      if (url === `/api/users/${CLIENT_ID}` && method === 'GET') {
        return jsonResponse(CLIENT_DETAIL_BASE);
      }

      if (url === `/api/users/${CLIENT_ID}` && method === 'DELETE') {
        listIncludesClient = false;
        return noBodyResponse(204);
      }

      if (url === LIST_KEY && method === 'GET') {
        listGetCount += 1;
        const clients = listIncludesClient
          ? [
              {
                id: CLIENT_ID,
                displayName: DISPLAY_NAME,
                status: 'active',
                createdAt: CLIENT_DETAIL_BASE.client.createdAt,
                updatedAt: CLIENT_DETAIL_BASE.client.updatedAt,
              },
            ]
          : [];

        return jsonResponse({ clients, nextCursor: '' });
      }

      throw new Error(`Unexpected fetch: ${method} ${url}`);
    });

    renderDetail(cache);

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: DISPLAY_NAME })).toBeInTheDocument();
    });

    const listGetsBefore = listGetCount;

    await user.click(screen.getByRole('button', { name: /^delete$/i }));

    const dialog = await screen.findByRole('dialog', { name: /delete client/i });
    await user.type(within(dialog).getByRole('textbox'), DISPLAY_NAME);
    await user.click(within(dialog).getByRole('button', { name: /^delete client$/i }));

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Users' })).toBeInTheDocument();
    });

    expect(showSpy).toHaveBeenCalledTimes(1);
    expect(showSpy).toHaveBeenCalledWith(
      expect.objectContaining({ message: 'Client deleted', color: 'green' }),
    );
    expect(listGetCount).toBeGreaterThan(listGetsBefore);
    expect(screen.queryByText(DISPLAY_NAME)).not.toBeInTheDocument();
  });

  it('revoke already-revoked API key: one failure notification, detail revalidation, no stale success', async () => {
    const showSpy = vi.spyOn(notifications, 'show');
    const user = userEvent.setup();
    const cache = new Map<unknown, unknown>();
    const fetchMock = vi.mocked(fetch);
    let detailHasKey = true;

    fetchMock.mockImplementation(async (input, init) => {
      const url = String(input);
      const method = init?.method ?? 'GET';

      if (url === `/api/users/${CLIENT_ID}` && method === 'GET') {
        const apiKeys = detailHasKey
          ? [
              {
                id: EXISTING_KEY_ID,
                clientId: CLIENT_ID,
                keyPrefix: 'ak_live_',
                status: 'active',
                createdAt: '2025-02-03T08:00:00Z',
              },
            ]
          : [];

        return jsonResponse({ ...CLIENT_DETAIL_BASE, apiKeys });
      }

      if (
        url === `/api/users/${CLIENT_ID}/api-keys/${EXISTING_KEY_ID}` &&
        method === 'DELETE'
      ) {
        detailHasKey = false;
        return jsonResponse(
          { error: 'not_found', message: 'API key already revoked' },
          404,
        );
      }

      throw new Error(`Unexpected fetch: ${method} ${url}`);
    });

    renderDetail(cache);

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: DISPLAY_NAME })).toBeInTheDocument();
    });

    const detailGetsBefore = countDetailGets(fetchMock);

    await user.click(screen.getByRole('tab', { name: 'API Keys' }));
    expect(screen.getByText(EXISTING_KEY_ID)).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: /revoke/i }));

    const confirmDialog = await screen.findByRole('dialog', { name: /revoke api key/i });
    await user.click(within(confirmDialog).getByRole('button', { name: /^revoke$/i }));

    await waitFor(() => {
      expect(showSpy).toHaveBeenCalledWith(
        expect.objectContaining({ message: 'API key already revoked', color: 'red' }),
      );
    });

    expect(showSpy).toHaveBeenCalledTimes(1);
    expect(showSpy).not.toHaveBeenCalledWith(
      expect.objectContaining({ message: 'API key revoked', color: 'green' }),
    );

    await waitFor(() => {
      expect(screen.getByTestId('api-keys-empty-state')).toBeInTheDocument();
    });

    expect(countDetailGets(fetchMock)).toBeGreaterThan(detailGetsBefore);
    expect(screen.queryByText(EXISTING_KEY_ID)).not.toBeInTheDocument();
  });
});
