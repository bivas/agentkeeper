import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { Notifications } from '@mantine/notifications';
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createMemoryRouter, RouterProvider, useParams } from 'react-router-dom';
import { SWRConfig } from 'swr';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { UsersListRoute } from '../../../src/features/users/UsersListRoute';

const CLIENT_A = {
  id: '550e8400-e29b-41d4-a716-446655440000',
  displayName: 'Acme Corp',
  status: 'active' as const,
  createdAt: '2025-01-15T10:00:00Z',
  updatedAt: '2025-06-01T12:00:00Z',
  activeSessionCount: 3,
  activeSessionCountCapped: false,
};

const CLIENT_B = {
  id: '6ba7b810-9dad-11d1-80b4-00c04fd430c8',
  displayName: 'Beta LLC',
  status: 'suspended' as const,
  createdAt: '2025-02-20T08:30:00Z',
  updatedAt: '2025-05-10T09:15:00Z',
  activeSessionCount: 0,
  activeSessionCountCapped: false,
};

const CLIENT_C = {
  id: '6ba7b811-9dad-11d1-80b4-00c04fd430c8',
  displayName: 'Gamma Inc',
  status: 'active' as const,
  createdAt: '2025-03-01T14:00:00Z',
  updatedAt: '2025-04-01T16:45:00Z',
  activeSessionCount: 50,
  activeSessionCountCapped: true,
};

function jsonResponse(body: unknown, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.resolve(body),
  } as Response;
}

function ClientDetailStub() {
  const { clientId } = useParams();
  return <div>Client detail {clientId}</div>;
}

function renderList(initialEntry = '/users') {
  const router = createMemoryRouter(
    [
      { path: '/users', element: <UsersListRoute /> },
      { path: '/users/:clientId', element: <ClientDetailStub /> },
    ],
    { initialEntries: [initialEntry] },
  );

  return render(
    <MantineProvider>
      <Notifications />
      <SWRConfig value={{ provider: () => new Map(), dedupingInterval: 0 }}>
        <RouterProvider router={router} />
      </SWRConfig>
    </MantineProvider>,
  );
}

function parseUsersUrl(url: string): URLSearchParams {
  return new URL(url, 'http://localhost').searchParams;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('Users list (US1)', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn());
  });

  it('renders table columns including display name, id copy, status, timestamps, and active session count', async () => {
    vi.mocked(fetch).mockResolvedValue(
      jsonResponse({ clients: [CLIENT_A, CLIENT_B], nextCursor: '' }),
    );

    renderList();

    await waitFor(() => {
      expect(screen.getByRole('table')).toBeInTheDocument();
    });

    expect(screen.getByRole('columnheader', { name: /display name/i })).toBeInTheDocument();
    expect(screen.getByRole('columnheader', { name: /^id$/i })).toBeInTheDocument();
    expect(screen.getByRole('columnheader', { name: /status/i })).toBeInTheDocument();
    expect(screen.getByRole('columnheader', { name: /created/i })).toBeInTheDocument();
    expect(screen.getByRole('columnheader', { name: /updated/i })).toBeInTheDocument();
    expect(screen.getByRole('columnheader', { name: /active sessions/i })).toBeInTheDocument();

    const row = screen.getByRole('row', { name: new RegExp(CLIENT_A.displayName, 'i') });
    expect(within(row).getByText(CLIENT_A.displayName)).toBeInTheDocument();
    expect(within(row).getByRole('button', { name: 'Copy id' })).toBeInTheDocument();
    expect(within(row).getByText('active')).toBeInTheDocument();
    expect(within(row).getByTestId('client-active-session-count')).toHaveTextContent('3');
  });

  it('renders a capped active-session count with a trailing plus sign', async () => {
    vi.mocked(fetch).mockResolvedValue(
      jsonResponse({ clients: [CLIENT_C], nextCursor: '' }),
    );

    renderList();

    await waitFor(() => {
      expect(screen.getByText(CLIENT_C.displayName)).toBeInTheDocument();
    });

    const row = screen.getByRole('row', { name: new RegExp(CLIENT_C.displayName, 'i') });
    expect(within(row).getByTestId('client-active-session-count')).toHaveTextContent('50+');
  });

  it('toggles client-side sort when a column header is clicked', async () => {
    vi.mocked(fetch).mockResolvedValue(
      jsonResponse({ clients: [CLIENT_B, CLIENT_A, CLIENT_C], nextCursor: '' }),
    );

    const user = userEvent.setup();
    renderList();

    await waitFor(() => {
      expect(screen.getByText(CLIENT_A.displayName)).toBeInTheDocument();
    });

    const getDisplayNames = () =>
      screen
        .getAllByRole('row')
        .slice(1)
        .map((row) => within(row).getAllByRole('cell')[0].textContent);

    expect(getDisplayNames()).toEqual(['Beta LLC', 'Acme Corp', 'Gamma Inc']);

    await user.click(screen.getByRole('button', { name: /^Display name/i }));
    expect(getDisplayNames()).toEqual(['Acme Corp', 'Beta LLC', 'Gamma Inc']);

    await user.click(screen.getByRole('button', { name: /^Display name/i }));
    expect(getDisplayNames()).toEqual(['Gamma Inc', 'Beta LLC', 'Acme Corp']);
  });

  it('walks the cursor stack with Next and Previous pagination', async () => {
    const user = userEvent.setup();
    const fetchMock = vi.mocked(fetch);

    fetchMock.mockImplementation(async (input) => {
      const url = String(input);
      const cursor = parseUsersUrl(url).get('cursor') ?? '';

      if (cursor === '') {
        return jsonResponse({
          clients: [CLIENT_A],
          nextCursor: 'cursor-page-2',
        });
      }

      if (cursor === 'cursor-page-2') {
        return jsonResponse({
          clients: [CLIENT_B],
          nextCursor: 'cursor-page-3',
        });
      }

      if (cursor === 'cursor-page-3') {
        return jsonResponse({
          clients: [CLIENT_C],
          nextCursor: '',
        });
      }

      throw new Error(`Unexpected cursor: ${cursor}`);
    });

    renderList();

    await waitFor(() => {
      expect(screen.getByText(CLIENT_A.displayName)).toBeInTheDocument();
    });

    await user.click(screen.getByRole('button', { name: 'Next page' }));
    await waitFor(() => {
      expect(screen.getByText(CLIENT_B.displayName)).toBeInTheDocument();
    });

    await user.click(screen.getByRole('button', { name: 'Next page' }));
    await waitFor(() => {
      expect(screen.getByText(CLIENT_C.displayName)).toBeInTheDocument();
    });

    await user.click(screen.getByRole('button', { name: 'Previous page' }));
    await waitFor(() => {
      expect(screen.getByText(CLIENT_B.displayName)).toBeInTheDocument();
    });

    await user.click(screen.getByRole('button', { name: 'Previous page' }));
    await waitFor(() => {
      expect(screen.getByText(CLIENT_A.displayName)).toBeInTheDocument();
    });

    await waitFor(() => {
      const requestedCursors = fetchMock.mock.calls.map(([input]) =>
        parseUsersUrl(String(input)).get('cursor'),
      );
      expect(requestedCursors).toEqual([
        null,
        'cursor-page-2',
        'cursor-page-3',
        'cursor-page-2',
        null,
      ]);
    });
  });

  it('narrows results with name search and status filter, including when combined', async () => {
    const user = userEvent.setup();
    const fetchMock = vi.mocked(fetch);

    fetchMock.mockImplementation(async (input) => {
      const params = parseUsersUrl(String(input));
      const name = params.get('name') ?? '';
      const statuses = params.getAll('status');

      let clients = [CLIENT_A, CLIENT_B, CLIENT_C];

      if (name) {
        clients = clients.filter((client) =>
          client.displayName.toLowerCase().includes(name.toLowerCase()),
        );
      }

      if (statuses.length > 0) {
        clients = clients.filter((client) => statuses.includes(client.status));
      }

      return jsonResponse({ clients, nextCursor: '' });
    });

    renderList();

    await waitFor(() => {
      expect(screen.getByText(CLIENT_A.displayName)).toBeInTheDocument();
    });
    expect(screen.getByText(CLIENT_B.displayName)).toBeInTheDocument();
    expect(screen.getByText(CLIENT_C.displayName)).toBeInTheDocument();

    const searchInput = screen.getByRole('textbox', { name: /search by name/i });
    await user.clear(searchInput);
    await user.type(searchInput, 'Beta');

    await waitFor(() => {
      expect(screen.queryByText(CLIENT_A.displayName)).not.toBeInTheDocument();
      expect(screen.getByText(CLIENT_B.displayName)).toBeInTheDocument();
      expect(screen.queryByText(CLIENT_C.displayName)).not.toBeInTheDocument();
    });

    await user.clear(searchInput);
    await waitFor(() => {
      expect(screen.getByText(CLIENT_A.displayName)).toBeInTheDocument();
    });

    await user.click(screen.getByRole('checkbox', { name: 'active' }));

    await waitFor(() => {
      expect(screen.getByText(CLIENT_A.displayName)).toBeInTheDocument();
      expect(screen.queryByText(CLIENT_B.displayName)).not.toBeInTheDocument();
      expect(screen.getByText(CLIENT_C.displayName)).toBeInTheDocument();
    });

    await user.type(searchInput, 'Acme');
    await waitFor(() => {
      expect(screen.getByText(CLIENT_A.displayName)).toBeInTheDocument();
      expect(screen.queryByText(CLIENT_B.displayName)).not.toBeInTheDocument();
      expect(screen.queryByText(CLIENT_C.displayName)).not.toBeInTheDocument();
    });
  });

  it('renders an explicit empty state when no clients match', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse({ clients: [], nextCursor: '' }));

    renderList();

    await waitFor(() => {
      expect(screen.getByTestId('clients-empty-state')).toBeInTheDocument();
    });
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('renders an error state with Retry that re-issues the identical request', async () => {
    const user = userEvent.setup();
    const fetchMock = vi.mocked(fetch);
    let callCount = 0;

    fetchMock.mockImplementation(async (input) => {
      callCount += 1;
      if (callCount === 1) {
        return jsonResponse({ error: 'upstream_unavailable' }, 503);
      }

      const url = String(input);
      expect(url).toContain('/api/users?pageSize=50');
      return jsonResponse({ clients: [CLIENT_A], nextCursor: '' });
    });

    renderList('/users?name=Acme');

    await waitFor(() => {
      expect(screen.getByTestId('clients-error-state')).toBeInTheDocument();
    });

    await user.click(screen.getByRole('button', { name: 'Retry' }));

    await waitFor(() => {
      expect(screen.getByText(CLIENT_A.displayName)).toBeInTheDocument();
    });

    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(String(fetchMock.mock.calls[0]?.[0])).toContain('name=Acme');
    expect(String(fetchMock.mock.calls[1]?.[0])).toContain('name=Acme');
  });

  it('navigates to client detail when a row is activated', async () => {
    vi.mocked(fetch).mockResolvedValue(
      jsonResponse({ clients: [CLIENT_A, CLIENT_B], nextCursor: '' }),
    );

    const user = userEvent.setup();
    renderList();

    await waitFor(() => {
      expect(screen.getByText(CLIENT_A.displayName)).toBeInTheDocument();
    });

    const row = screen.getByRole('row', { name: new RegExp(CLIENT_A.displayName, 'i') });
    await user.click(row);

    await waitFor(() => {
      expect(screen.getByText(`Client detail ${CLIENT_A.id}`)).toBeInTheDocument();
    });
  });
});
