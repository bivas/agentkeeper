import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { Notifications } from '@mantine/notifications';
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createMemoryRouter, RouterProvider } from 'react-router-dom';
import { SWRConfig, type Cache } from 'swr';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { buildClientsUrl } from '../../../src/features/users/api';
import { clientListFilterDefaults } from '../../../src/features/users/filters';
import { ClientDetailRoute } from '../../../src/features/users/ClientDetailRoute';
import { UsersListRoute } from '../../../src/features/users/UsersListRoute';

const CLIENT_ID = '550e8400-e29b-41d4-a716-446655440000';
const DISPLAY_NAME = 'Acme Corp';

const CLIENT_DETAIL = {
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
  apiKeys: [],
  activeSessionCount: 0,
  activeSessionCountCapped: false,
};

const OTHER_CLIENT = {
  id: '6ba7b810-9dad-11d1-80b4-00c04fd430c8',
  displayName: 'Beta LLC',
  status: 'active' as const,
  createdAt: '2025-02-20T08:30:00Z',
  updatedAt: '2025-05-10T09:15:00Z',
  activeSessionCount: 0,
  activeSessionCountCapped: false,
};

const LIST_KEY = buildClientsUrl(clientListFilterDefaults, { mode: 'cursor', cursor: '' });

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

function renderApp(cache: Cache, initialEntry = `/users/${CLIENT_ID}`) {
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

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('Delete client (US7)', () => {

  it('keeps delete confirm disabled for wrong-case and trailing-space typed values', async () => {
    const user = userEvent.setup();
    const cache = new Map() as Cache;

    vi.stubGlobal(
      'fetch',
      vi.fn(async (input) => {
        const url = String(input);

        if (url === `/api/users/${CLIENT_ID}`) {
          return jsonResponse(CLIENT_DETAIL);
        }

        throw new Error(`Unexpected fetch: ${url}`);
      }),
    );

    renderApp(cache);

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: DISPLAY_NAME })).toBeInTheDocument();
    });

    await user.click(screen.getByRole('button', { name: /^delete$/i }));

    const dialog = await screen.findByRole('dialog', { name: /delete client/i });
    const confirmButton = within(dialog).getByRole('button', { name: /^delete client$/i });
    const input = within(dialog).getByRole('textbox');

    expect(confirmButton).toBeDisabled();

    await user.type(input, 'acme corp');
    expect(confirmButton).toBeDisabled();

    await user.clear(input);
    await user.type(input, `${DISPLAY_NAME} `);
    expect(confirmButton).toBeDisabled();

    await user.clear(input);
    await user.type(input, DISPLAY_NAME);
    expect(confirmButton).toBeEnabled();
  });

  it('deletes the client on exact display-name match, notifies, revalidates the list, and navigates to /users', async () => {
    const user = userEvent.setup();
    const cache = new Map() as Cache;
    let listIncludesDeletedClient = true;
    let listGetCount = 0;
    let deleteCalled = false;

    const installFetchMock = () => {
      vi.stubGlobal(
        'fetch',
        vi.fn(async (input, init) => {
          const url = String(input);
          const method = init?.method ?? 'GET';

          if (url === `/api/users/${CLIENT_ID}` && method === 'GET') {
            return jsonResponse(CLIENT_DETAIL);
          }

          if (url === `/api/users/${CLIENT_ID}` && method === 'DELETE') {
            deleteCalled = true;
            listIncludesDeletedClient = false;
            return noBodyResponse(204);
          }

          if (url === LIST_KEY && method === 'GET') {
            listGetCount += 1;
            const clients = listIncludesDeletedClient
              ? [
                  {
                    id: CLIENT_ID,
                    displayName: DISPLAY_NAME,
                    status: 'active',
                    createdAt: CLIENT_DETAIL.client.createdAt,
                    updatedAt: CLIENT_DETAIL.client.updatedAt,
                    activeSessionCount: 0,
                    activeSessionCountCapped: false,
                  },
                  OTHER_CLIENT,
                ]
              : [OTHER_CLIENT];

            return jsonResponse({ clients, nextCursor: '' });
          }

          throw new Error(`Unexpected fetch: ${method} ${url}`);
        }),
      );
    };

    installFetchMock();

    renderApp(cache);

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: DISPLAY_NAME })).toBeInTheDocument();
    });

    await user.click(screen.getByRole('button', { name: /^delete$/i }));

    const dialog = await screen.findByRole('dialog', { name: /delete client/i });
    await user.type(within(dialog).getByRole('textbox'), DISPLAY_NAME);
    installFetchMock();
    await user.click(within(dialog).getByRole('button', { name: /^delete client$/i }));

    await waitFor(() => {
      expect(screen.getByText(/client deleted/i)).toBeInTheDocument();
    });

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Users' })).toBeInTheDocument();
    });

    await waitFor(() => {
      expect(screen.queryByText(DISPLAY_NAME)).not.toBeInTheDocument();
      expect(screen.getByText('Beta LLC')).toBeInTheDocument();
    });

    expect(deleteCalled).toBe(true);
    expect(listGetCount).toBeGreaterThanOrEqual(1);
  });

  it('surfaces a 404 envelope message on already-deleted failure and still revalidates the list', async () => {
    const user = userEvent.setup();
    const cache = new Map() as Cache;
    let listGetCount = 0;

    const installFetchMock = () => {
      vi.stubGlobal(
        'fetch',
        vi.fn(async (input, init) => {
          const url = String(input);
          const method = init?.method ?? 'GET';

          if (url === `/api/users/${CLIENT_ID}` && method === 'GET') {
            return jsonResponse(CLIENT_DETAIL);
          }

          if (url === `/api/users/${CLIENT_ID}` && method === 'DELETE') {
            return jsonResponse(
              { error: 'not_found', message: 'Client already deleted' },
              404,
            );
          }

          if (url === LIST_KEY && method === 'GET') {
            listGetCount += 1;
            return jsonResponse({
              clients: [
                {
                  id: CLIENT_ID,
                  displayName: DISPLAY_NAME,
                  status: 'active',
                  createdAt: CLIENT_DETAIL.client.createdAt,
                  updatedAt: CLIENT_DETAIL.client.updatedAt,
                  activeSessionCount: 0,
                  activeSessionCountCapped: false,
                },
              ],
              nextCursor: '',
            });
          }

          throw new Error(`Unexpected fetch: ${method} ${url}`);
        }),
      );
    };

    installFetchMock();

    renderApp(cache, '/users');

    await waitFor(() => {
      expect(screen.getByText(DISPLAY_NAME)).toBeInTheDocument();
    });

    const listGetsBeforeDelete = listGetCount;

    await user.click(screen.getByRole('row', { name: new RegExp(DISPLAY_NAME, 'i') }));

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: DISPLAY_NAME })).toBeInTheDocument();
    });

    await user.click(screen.getByRole('button', { name: /^delete$/i }));

    const dialog = await screen.findByRole('dialog', { name: /delete client/i });
    await user.type(within(dialog).getByRole('textbox'), DISPLAY_NAME);
    installFetchMock();
    await user.click(within(dialog).getByRole('button', { name: /^delete client$/i }));

    await waitFor(() => {
      expect(screen.getByText('Client already deleted')).toBeInTheDocument();
    });

    expect(screen.getByRole('heading', { name: DISPLAY_NAME })).toBeInTheDocument();

    await waitFor(() => {
      expect(listGetCount).toBeGreaterThan(listGetsBeforeDelete);
    });
  });
});
