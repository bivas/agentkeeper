import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { Notifications } from '@mantine/notifications';
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import dayjs from 'dayjs';
import { createElement, type ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { SWRConfig } from 'swr';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type {
  ClientSessionsPage,
  GroupedSessionsPage,
} from '../../../src/features/sessions/api/schemas';
import { SessionsTab } from '../../../src/features/sessions/SessionsTab';

const FAKE_NOW_ISO = '2025-06-01T12:00:00.000Z';
const FAKE_NOW_MS = Date.parse(FAKE_NOW_ISO);

const CLIENT_ID = '11111111-1111-1111-1111-111111111111';

const ACTIVE_ONLY_GROUPED: GroupedSessionsPage = {
  groups: [
    {
      clientId: CLIENT_ID,
      clientName: 'Acme Corp',
      sessionCount: 1,
      earliestCreatedAt: '2025-06-01T10:00:00.000Z',
      latestExpiresAt: '2030-06-01T10:00:00.000Z',
      latestActivityAt: '2025-06-01T11:00:00.000Z',
      latestRotationAt: '2025-06-01T10:30:00.000Z',
    },
  ],
  nextCursor: '',
};

const ACTIVE_ONLY_FLAT: ClientSessionsPage = {
  sessions: [
    {
      sessionId: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
      clientId: CLIENT_ID,
      status: 'active',
      createdAt: '2025-06-01T10:00:00.000Z',
      expiresAt: '2030-06-01T10:00:00.000Z',
      lastActivityAt: '2025-06-01T11:00:00.000Z',
    },
  ],
  nextCursor: '',
};

const RECENT24H_GROUPED: GroupedSessionsPage = {
  groups: [
    {
      clientId: CLIENT_ID,
      clientName: 'Acme Corp',
      sessionCount: 3,
      earliestCreatedAt: '2025-05-31T10:00:00.000Z',
      latestExpiresAt: '2030-06-01T10:00:00.000Z',
      latestActivityAt: '2025-06-01T11:00:00.000Z',
      latestRotationAt: '2025-06-01T10:30:00.000Z',
    },
  ],
  nextCursor: '',
};

const RECENT24H_FLAT: ClientSessionsPage = {
  sessions: [
    {
      sessionId: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
      clientId: CLIENT_ID,
      status: 'active',
      createdAt: '2025-06-01T10:00:00.000Z',
      expiresAt: '2030-06-01T10:00:00.000Z',
      lastActivityAt: '2025-06-01T11:00:00.000Z',
    },
    {
      sessionId: 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb',
      clientId: CLIENT_ID,
      status: 'expired',
      createdAt: '2025-05-31T08:00:00.000Z',
      expiresAt: '2025-06-01T08:00:00.000Z',
      lastActivityAt: '2025-06-01T08:30:00.000Z',
    },
    {
      sessionId: 'cccccccc-cccc-cccc-cccc-cccccccccccc',
      clientId: CLIENT_ID,
      status: 'revoked',
      createdAt: '2025-05-31T09:00:00.000Z',
      expiresAt: '2030-06-01T09:00:00.000Z',
      lastActivityAt: '2025-06-01T09:30:00.000Z',
    },
  ],
  nextCursor: '',
};

function jsonResponse(body: unknown, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.resolve(body),
  } as Response;
}

function isGroupedSessionsRequest(url: string): boolean {
  const parsed = new URL(url, 'http://localhost');
  return parsed.pathname.endsWith('/api/sessions') && parsed.searchParams.get('group') !== 'false';
}

function isFlatSessionsRequest(url: string): boolean {
  const parsed = new URL(url, 'http://localhost');
  return (
    parsed.pathname.endsWith('/api/sessions') &&
    parsed.searchParams.get('group') === 'false' &&
    parsed.searchParams.get('client_id') === CLIENT_ID
  );
}

function expectActiveOnlyQuery(url: string) {
  const parsed = new URL(url, 'http://localhost');
  expect(parsed.searchParams.getAll('status')).toEqual(['active']);
  expect(parsed.searchParams.get('start')).toBeNull();
  expect(parsed.searchParams.get('end')).toBeNull();
}

function expectRecent24hQuery(url: string) {
  const parsed = new URL(url, 'http://localhost');
  expect(parsed.searchParams.getAll('status').sort()).toEqual(['active', 'expired', 'revoked']);
  expect(parsed.searchParams.get('start')).toBe(dayjs(FAKE_NOW_ISO).subtract(24, 'hour').toISOString());
  expect(parsed.searchParams.get('end')).toBe(FAKE_NOW_ISO);
}

function latestActiveOnlyGroupedUrl(): string | undefined {
  const calls = vi.mocked(fetch).mock.calls;
  for (let index = calls.length - 1; index >= 0; index -= 1) {
    const url = calls[index]?.[0];
    if (typeof url === 'string' && isGroupedSessionsRequest(url)) {
      const parsed = new URL(url, 'http://localhost');
      if (parsed.searchParams.getAll('status').join() === 'active') {
        return url;
      }
    }
  }
  return undefined;
}

function latestRecent24hGroupedUrl(): string | undefined {
  const calls = vi.mocked(fetch).mock.calls;
  for (let index = calls.length - 1; index >= 0; index -= 1) {
    const url = calls[index]?.[0];
    if (typeof url === 'string' && isGroupedSessionsRequest(url)) {
      const parsed = new URL(url, 'http://localhost');
      const statuses = parsed.searchParams.getAll('status');
      if (
        statuses.includes('expired') &&
        statuses.includes('revoked') &&
        parsed.searchParams.has('start')
      ) {
        return url;
      }
    }
  }
  return undefined;
}

function createWrapper(initialEntry = '/sessions') {
  return function Wrapper({ children }: { children: ReactNode }) {
    return createElement(
      MantineProvider,
      null,
      createElement(Notifications),
      createElement(
        MemoryRouter,
        { initialEntries: [initialEntry] },
        createElement(
          SWRConfig,
          { value: { provider: () => new Map(), dedupingInterval: 0 } },
          children,
        ),
      ),
    );
  };
}

function renderSessionsTab() {
  return render(<SessionsTab />, { wrapper: createWrapper() });
}

function getSessionRow(sessionId: string) {
  const row = screen.getByRole('row', { name: new RegExp(sessionId.slice(0, 8)) });
  return within(row);
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe('Sessions view toggle (US4)', () => {
  beforeEach(() => {
    vi.setSystemTime(FAKE_NOW_MS);

    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string) => {
        if (isGroupedSessionsRequest(url)) {
          const parsed = new URL(url, 'http://localhost');
          const statuses = parsed.searchParams.getAll('status');
          const isRecent =
            statuses.includes('expired') &&
            statuses.includes('revoked') &&
            parsed.searchParams.has('start') &&
            parsed.searchParams.has('end');
          return Promise.resolve(jsonResponse(isRecent ? RECENT24H_GROUPED : ACTIVE_ONLY_GROUPED));
        }
        if (isFlatSessionsRequest(url)) {
          const parsed = new URL(url, 'http://localhost');
          const statuses = parsed.searchParams.getAll('status');
          const isRecent =
            statuses.includes('expired') &&
            statuses.includes('revoked') &&
            parsed.searchParams.has('start') &&
            parsed.searchParams.has('end');
          return Promise.resolve(jsonResponse(isRecent ? RECENT24H_FLAT : ACTIVE_ONLY_FLAT));
        }
        return Promise.resolve(jsonResponse({}, 404));
      }),
    );
  });

  it('defaults to active-only and sends status=active on the grouped read', async () => {
    renderSessionsTab();

    expect(screen.getByRole('radio', { name: 'Active only' })).toBeChecked();
    expect(screen.getByRole('radio', { name: 'Recent (24h)' })).not.toBeChecked();

    await screen.findByRole('row', { name: /Acme Corp/ });

    await waitFor(() => {
      const groupedUrl = latestActiveOnlyGroupedUrl();
      expect(groupedUrl).toBeDefined();
      expectActiveOnlyQuery(groupedUrl!);
    });
  });

  it('switches to recent-24h with the full status window and shows expired/revoked statuses', async () => {
    const user = userEvent.setup();
    renderSessionsTab();

    await screen.findByRole('row', { name: /Acme Corp/ });

    await user.click(screen.getByRole('radio', { name: 'Recent (24h)' }));

    await screen.findByRole('row', { name: /Acme Corp/ });

    await waitFor(() => {
      const groupedUrl = latestRecent24hGroupedUrl();
      expect(groupedUrl).toBeDefined();
      expectRecent24hQuery(groupedUrl!);
    });

    await user.click(screen.getByRole('button', { name: /Expand Acme Corp/i }));

    expect(await screen.findByRole('row', { name: /aaaaaaaa/ })).toBeInTheDocument();
    expect(screen.getByRole('row', { name: /bbbbbbbb/ })).toBeInTheDocument();
    expect(screen.getByRole('row', { name: /cccccccc/ })).toBeInTheDocument();

    expect(
      getSessionRow('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb').getByTestId('session-status-badge'),
    ).toHaveTextContent('expired');
    expect(
      getSessionRow('cccccccc-cccc-cccc-cccc-cccccccccccc').getByTestId('session-status-badge'),
    ).toHaveTextContent('revoked');
  });

  it('switching back to active-only restores the query and result set', async () => {
    const user = userEvent.setup();
    renderSessionsTab();

    await screen.findByRole('row', { name: /Acme Corp/ });

    await user.click(screen.getByRole('radio', { name: 'Recent (24h)' }));
    await screen.findByRole('row', { name: /Acme Corp/ });
    await user.click(screen.getByRole('button', { name: /Expand Acme Corp/i }));
    expect(await screen.findByRole('row', { name: /bbbbbbbb/ })).toBeInTheDocument();

    await user.click(screen.getByRole('radio', { name: 'Active only' }));

    await waitFor(() => {
      const groupedUrl = latestActiveOnlyGroupedUrl();
      expect(groupedUrl).toBeDefined();
      expectActiveOnlyQuery(groupedUrl!);
    });

    await waitFor(() => {
      expect(screen.queryByRole('row', { name: /bbbbbbbb/ })).not.toBeInTheDocument();
      expect(screen.queryByRole('row', { name: /cccccccc/ })).not.toBeInTheDocument();
    });
  });
});
