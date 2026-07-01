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

const CLIENT_DETAIL_WITH_SESSIONS = {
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
  activeSessionCount: 5,
  activeSessionCountCapped: false,
};

const CLIENT_DETAIL_CAPPED_SESSIONS = {
  ...CLIENT_DETAIL_WITH_SESSIONS,
  activeSessionCount: 3,
  activeSessionCountCapped: true,
};

const CLIENT_DETAIL_NO_SESSIONS = {
  ...CLIENT_DETAIL_WITH_SESSIONS,
  activeSessionCount: 0,
  activeSessionCountCapped: false,
};

function jsonResponse(body: unknown, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.resolve(body),
  } as Response;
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
});

describe('Sessions (US6)', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn());
  });

  it('renders the active-session summary including the capped lower-bound case', async () => {
    const user = userEvent.setup();
    const cache = new Map<unknown, unknown>();

    vi.mocked(fetch).mockImplementation(async (input) => {
      const url = String(input);

      if (url === `/api/users/${CLIENT_ID}`) {
        return jsonResponse(CLIENT_DETAIL_CAPPED_SESSIONS);
      }

      throw new Error(`Unexpected fetch: ${url}`);
    });

    renderDetail(cache);

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Acme Corp' })).toBeInTheDocument();
    });

    await user.click(screen.getByRole('tab', { name: 'Sessions' }));

    const panel = screen.getByRole('tabpanel');
    expect(within(panel).getByTestId('sessions-active-count')).toHaveTextContent('3+');
  });

  it('renders an empty state when there are no active sessions', async () => {
    const user = userEvent.setup();
    const cache = new Map<unknown, unknown>();

    vi.mocked(fetch).mockImplementation(async (input) => {
      const url = String(input);

      if (url === `/api/users/${CLIENT_ID}`) {
        return jsonResponse(CLIENT_DETAIL_NO_SESSIONS);
      }

      throw new Error(`Unexpected fetch: ${url}`);
    });

    renderDetail(cache);

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Acme Corp' })).toBeInTheDocument();
    });

    await user.click(screen.getByRole('tab', { name: 'Sessions' }));

    expect(screen.getByTestId('sessions-empty-state')).toBeInTheDocument();
  });

  it('revokes all sessions after typed confirmation, notifies revokedCount, and refreshes the summary', async () => {
    const user = userEvent.setup();
    const cache = new Map<unknown, unknown>();
    let activeSessionCount = CLIENT_DETAIL_WITH_SESSIONS.activeSessionCount;

    const fetchMock = vi.mocked(fetch);
    fetchMock.mockImplementation(async (input, init) => {
      const url = String(input);
      const method = init?.method ?? 'GET';

      if (url === `/api/users/${CLIENT_ID}` && method === 'GET') {
        return jsonResponse({
          ...CLIENT_DETAIL_WITH_SESSIONS,
          activeSessionCount,
        });
      }

      if (url === `/api/users/${CLIENT_ID}/sessions/revoke-all` && method === 'POST') {
        activeSessionCount = 0;
        return jsonResponse({ clientId: CLIENT_ID, revokedCount: 5 });
      }

      throw new Error(`Unexpected fetch: ${method} ${url}`);
    });

    renderDetail(cache);

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Acme Corp' })).toBeInTheDocument();
    });

    await user.click(screen.getByRole('tab', { name: 'Sessions' }));

    const panel = screen.getByRole('tabpanel');
    expect(within(panel).getByTestId('sessions-active-count')).toHaveTextContent('5');

    await user.click(screen.getByRole('button', { name: /revoke all/i }));

    const dialog = await screen.findByRole('dialog', { name: /revoke all sessions/i });
    const confirmButton = within(dialog).getByRole('button', { name: /^revoke all$/i });
    const input = within(dialog).getByRole('textbox');

    expect(confirmButton).toBeDisabled();

    await user.type(input, 'revoke');
    expect(confirmButton).toBeDisabled();

    await user.clear(input);
    await user.type(input, 'REVOKE');
    expect(confirmButton).toBeEnabled();

    await user.click(confirmButton);

    await waitFor(() => {
      expect(screen.getByText(/revoked 5 session/i)).toBeInTheDocument();
    });

    await waitFor(() => {
      expect(within(screen.getByRole('tabpanel')).getByTestId('sessions-empty-state')).toBeInTheDocument();
    });

    expect(fetchMock).toHaveBeenCalledWith(
      `/api/users/${CLIENT_ID}/sessions/revoke-all`,
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({}),
      }),
    );

    const detailGets = fetchMock.mock.calls.filter(
      ([url, init]) => String(url) === `/api/users/${CLIENT_ID}` && (init?.method ?? 'GET') === 'GET',
    );
    expect(detailGets.length).toBeGreaterThanOrEqual(2);
  });

  it('renders an error state with Retry when the detail fetch fails after load', async () => {
    const user = userEvent.setup();
    const cache = new Map<unknown, unknown>();
    let detailGetCount = 0;

    const fetchMock = vi.mocked(fetch);
    fetchMock.mockImplementation(async (input, init) => {
      const url = String(input);
      const method = init?.method ?? 'GET';

      if (url === `/api/users/${CLIENT_ID}` && method === 'GET') {
        detailGetCount += 1;

        if (detailGetCount === 1) {
          return jsonResponse(CLIENT_DETAIL_WITH_SESSIONS);
        }

        if (detailGetCount === 2) {
          return jsonResponse({ error: 'upstream_unavailable', message: 'Upstream unavailable' }, 502);
        }

        return jsonResponse(CLIENT_DETAIL_NO_SESSIONS);
      }

      if (url === `/api/users/${CLIENT_ID}/sessions/revoke-all` && method === 'POST') {
        return jsonResponse({ clientId: CLIENT_ID, revokedCount: 5 });
      }

      throw new Error(`Unexpected fetch: ${method} ${url}`);
    });

    renderDetail(cache);

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Acme Corp' })).toBeInTheDocument();
    });

    await user.click(screen.getByRole('tab', { name: 'Sessions' }));

    await user.click(screen.getByRole('button', { name: /revoke all/i }));

    const dialog = await screen.findByRole('dialog', { name: /revoke all sessions/i });
    await user.type(within(dialog).getByRole('textbox'), 'REVOKE');
    await user.click(within(dialog).getByRole('button', { name: /^revoke all$/i }));

    await waitFor(() => {
      expect(screen.getByTestId('sessions-error-state')).toBeInTheDocument();
    });

    await user.click(
      within(screen.getByTestId('sessions-error-state')).getByRole('button', { name: 'Retry' }),
    );

    await waitFor(() => {
      expect(screen.getByTestId('sessions-empty-state')).toBeInTheDocument();
    });

    const detailGets = fetchMock.mock.calls.filter(
      ([url, init]) => String(url) === `/api/users/${CLIENT_ID}` && (init?.method ?? 'GET') === 'GET',
    );
    expect(detailGets).toHaveLength(3);
    expect(String(detailGets[0]?.[0])).toBe(`/api/users/${CLIENT_ID}`);
    expect(String(detailGets[1]?.[0])).toBe(`/api/users/${CLIENT_ID}`);
    expect(String(detailGets[2]?.[0])).toBe(`/api/users/${CLIENT_ID}`);
  });
});
