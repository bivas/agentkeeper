import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { Notifications } from '@mantine/notifications';
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import dayjs from 'dayjs';
import { createMemoryRouter, RouterProvider } from 'react-router-dom';
import { SWRConfig } from 'swr';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { ClientDetailRoute } from '../../../src/features/users/ClientDetailRoute';

const CLIENT_ID = '550e8400-e29b-41d4-a716-446655440000';

const CLIENT_DETAIL = {
  client: {
    id: CLIENT_ID,
    displayName: 'Acme Corp',
    status: 'active' as const,
    metadata: { env: 'prod', team: 'platform' },
    createdAt: '2025-01-15T10:00:00Z',
    updatedAt: '2025-06-01T12:00:00Z',
  },
  roles: [],
  pathRules: [],
  apiKeys: [],
  activeSessionCount: 0,
  activeSessionCountCapped: false,
};

const CLIENT_DETAIL_WITH_DATA = {
  ...CLIENT_DETAIL,
  roles: [
    {
      id: '6ba7b810-9dad-11d1-80b4-00c04fd430c8',
      name: 'admin',
      createdAt: '2025-02-01T08:00:00Z',
    },
  ],
  pathRules: [
    {
      id: '6ba7b811-9dad-11d1-80b4-00c04fd430c8',
      clientId: CLIENT_ID,
      pattern: '/api/**',
      patternType: 'glob',
      effect: 'allow',
      createdAt: '2025-02-02T08:00:00Z',
    },
  ],
  apiKeys: [
    {
      id: '6ba7b812-9dad-11d1-80b4-00c04fd430c8',
      clientId: CLIENT_ID,
      keyPrefix: 'ak_live_',
      status: 'active',
      createdAt: '2025-02-03T08:00:00Z',
    },
  ],
  activeSessionCount: 3,
  activeSessionCountCapped: true,
};

function jsonResponse(body: unknown, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.resolve(body),
  } as Response;
}

function renderDetail(initialEntry = `/users/${CLIENT_ID}`) {
  const router = createMemoryRouter(
    [{ path: '/users/:clientId', element: <ClientDetailRoute /> }],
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

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('Client detail (US3)', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn());
  });

  it('renders the header with display name, full id, status badge, and timestamps', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse(CLIENT_DETAIL));

    renderDetail();

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: CLIENT_DETAIL.client.displayName })).toBeInTheDocument();
    });

    expect(screen.getByTestId('copyable-id')).toHaveTextContent(CLIENT_ID);
    expect(screen.getByRole('button', { name: 'Copy id' })).toBeInTheDocument();
    expect(screen.getByText('active')).toBeInTheDocument();
    expect(
      screen.getByText(
        `Created ${dayjs(CLIENT_DETAIL.client.createdAt).format('YYYY-MM-DD HH:mm')}`,
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        `Updated ${dayjs(CLIENT_DETAIL.client.updatedAt).format('YYYY-MM-DD HH:mm')}`,
      ),
    ).toBeInTheDocument();
  });

  it('renders all sub-sections as reachable tabs', async () => {
    const user = userEvent.setup();
    vi.mocked(fetch).mockResolvedValue(jsonResponse(CLIENT_DETAIL_WITH_DATA));

    renderDetail();

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: CLIENT_DETAIL.client.displayName })).toBeInTheDocument();
    });

    const tabNames = ['Overview', 'Roles', 'Path Rules', 'API Keys', 'Credentials', 'Sessions'];

    for (const tabName of tabNames) {
      await user.click(screen.getByRole('tab', { name: tabName }));
      expect(screen.getByRole('tab', { name: tabName })).toHaveAttribute('data-active', 'true');
      expect(screen.getByRole('tabpanel')).toBeInTheDocument();
    }
  });

  it('renders explicit empty states for empty roles, path rules, and api keys', async () => {
    const user = userEvent.setup();
    vi.mocked(fetch).mockResolvedValue(jsonResponse(CLIENT_DETAIL));

    renderDetail();

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: CLIENT_DETAIL.client.displayName })).toBeInTheDocument();
    });

    await user.click(screen.getByRole('tab', { name: 'Roles' }));
    expect(screen.getByTestId('roles-empty-state')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();

    await user.click(screen.getByRole('tab', { name: 'Path Rules' }));
    expect(screen.getByTestId('path-rules-empty-state')).toBeInTheDocument();

    await user.click(screen.getByRole('tab', { name: 'API Keys' }));
    expect(screen.getByTestId('api-keys-empty-state')).toBeInTheDocument();

    await user.click(screen.getByRole('tab', { name: 'Credentials' }));
    expect(screen.getByTestId('credentials-empty-state')).toBeInTheDocument();

    await user.click(screen.getByRole('tab', { name: 'Sessions' }));
    expect(screen.getByTestId('sessions-empty-state')).toBeInTheDocument();
  });

  it('renders overview metadata and capped session count summary', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse(CLIENT_DETAIL_WITH_DATA));

    renderDetail();

    await waitFor(() => {
      expect(screen.getByText('env')).toBeInTheDocument();
    });

    expect(screen.getByText('prod')).toBeInTheDocument();
    expect(screen.getByText('team')).toBeInTheDocument();
    expect(screen.getByText('platform')).toBeInTheDocument();

    const overviewPanel = screen.getByRole('tabpanel');
    expect(within(overviewPanel).getByText(/3\+/)).toBeInTheDocument();
  });

  it('renders an overview empty state when metadata is absent', async () => {
    vi.mocked(fetch).mockResolvedValue(
      jsonResponse({
        ...CLIENT_DETAIL,
        client: { ...CLIENT_DETAIL.client, metadata: {} },
      }),
    );

    renderDetail();

    await waitFor(() => {
      expect(screen.getByTestId('overview-empty-state')).toBeInTheDocument();
    });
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
      expect(url).toBe(`/api/users/${CLIENT_ID}`);
      return jsonResponse(CLIENT_DETAIL);
    });

    renderDetail();

    await waitFor(() => {
      expect(screen.getByTestId('client-detail-error-state')).toBeInTheDocument();
    });

    await user.click(screen.getByRole('button', { name: 'Retry' }));

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: CLIENT_DETAIL.client.displayName })).toBeInTheDocument();
    });

    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(String(fetchMock.mock.calls[0]?.[0])).toBe(`/api/users/${CLIENT_ID}`);
    expect(String(fetchMock.mock.calls[1]?.[0])).toBe(`/api/users/${CLIENT_ID}`);
  });
});
