import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { Notifications } from '@mantine/notifications';
import { cleanup, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createElement, Fragment, type ReactNode, useEffect } from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { SWRConfig } from 'swr';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type {
  ClientSessionGroup,
  ClientSessionsPage,
  GroupedSessionsPage,
  SessionItem,
} from '../../../src/features/sessions/api/schemas';
import { SessionsTab } from '../../../src/features/sessions/SessionsTab';

const FAKE_NOW_ISO = '2025-06-01T12:00:00.000Z';
const FAKE_NOW_MS = Date.parse(FAKE_NOW_ISO);

const CLIENT_A = '11111111-1111-1111-1111-111111111111';
const CLIENT_B = '22222222-2222-2222-2222-222222222222';

const ACTIVE_GROUPS: ClientSessionGroup[] = [
  {
    clientId: CLIENT_A,
    clientName: 'Acme Corp',
    sessionCount: 1,
    earliestCreatedAt: '2025-06-01T10:00:00.000Z',
    latestExpiresAt: '2030-06-01T10:00:00.000Z',
    latestActivityAt: '2025-06-01T11:00:00.000Z',
    latestRotationAt: '2025-06-01T10:30:00.000Z',
  },
  {
    clientId: CLIENT_B,
    clientName: 'Beta Inc',
    sessionCount: 1,
    earliestCreatedAt: '2025-06-01T09:00:00.000Z',
    latestExpiresAt: '2030-06-01T09:00:00.000Z',
    latestActivityAt: '2025-06-01T09:30:00.000Z',
    latestRotationAt: '2019-05-01T09:00:00.000Z',
  },
];

const RECENT_GROUPS: ClientSessionGroup[] = [
  {
    clientId: CLIENT_A,
    clientName: 'Acme Corp',
    sessionCount: 3,
    earliestCreatedAt: '2025-05-31T08:00:00.000Z',
    latestExpiresAt: '2030-06-01T10:00:00.000Z',
    latestActivityAt: '2025-06-01T11:00:00.000Z',
    latestRotationAt: '2025-06-01T10:30:00.000Z',
  },
  {
    clientId: CLIENT_B,
    clientName: 'Beta Inc',
    sessionCount: 1,
    earliestCreatedAt: '2025-06-01T09:00:00.000Z',
    latestExpiresAt: '2030-06-01T09:00:00.000Z',
    latestActivityAt: '2025-06-01T09:30:00.000Z',
    latestRotationAt: '2019-05-01T09:00:00.000Z',
  },
];

const RECENT_SESSIONS_A: SessionItem[] = [
  {
    sessionId: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
    clientId: CLIENT_A,
    status: 'active',
    createdAt: '2025-06-01T10:00:00.000Z',
    expiresAt: '2030-06-01T10:00:00.000Z',
    lastActivityAt: '2025-06-01T11:00:00.000Z',
  },
  {
    sessionId: 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb',
    clientId: CLIENT_A,
    status: 'expired',
    createdAt: '2025-05-31T08:00:00.000Z',
    expiresAt: '2025-06-01T08:00:00.000Z',
    lastActivityAt: '2025-06-01T08:30:00.000Z',
  },
  {
    sessionId: 'cccccccc-cccc-cccc-cccc-cccccccccccc',
    clientId: CLIENT_A,
    status: 'revoked',
    createdAt: '2025-05-31T09:00:00.000Z',
    expiresAt: '2030-06-01T09:00:00.000Z',
    lastActivityAt: '2025-06-01T09:30:00.000Z',
  },
];

const RECENT_SESSIONS_B: SessionItem[] = [
  {
    sessionId: 'dddddddd-dddd-dddd-dddd-dddddddddddd',
    clientId: CLIENT_B,
    status: 'active',
    createdAt: '2025-06-01T09:00:00.000Z',
    expiresAt: '2030-06-01T09:00:00.000Z',
    lastActivityAt: '2025-06-01T09:30:00.000Z',
  },
];

let latestSearch = '';

function LocationCapture() {
  const location = useLocation();
  useEffect(() => {
    latestSearch = location.search;
  }, [location.search]);
  return null;
}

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
  return parsed.pathname.endsWith('/api/sessions') && parsed.searchParams.get('group') === 'false';
}

function isRecent24hRequest(parsed: URL): boolean {
  const statuses = parsed.searchParams.getAll('status');
  return (
    statuses.includes('expired') ||
    statuses.includes('revoked') ||
    (parsed.searchParams.has('start') && parsed.searchParams.has('end'))
  );
}

function filterGroupsByClient(
  groups: ClientSessionGroup[],
  clientId: string | null,
): ClientSessionGroup[] {
  if (!clientId) {
    return groups;
  }
  return groups.filter((group) => group.clientId === clientId);
}

function filterGroupsByStatus(
  groups: ClientSessionGroup[],
  clientId: string,
  statuses: string[],
  sessionsByClient: Record<string, SessionItem[]>,
): ClientSessionGroup[] {
  const sessions = sessionsByClient[clientId] ?? [];
  const matchingCount = sessions.filter((session) => statuses.includes(session.status)).length;
  if (matchingCount === 0) {
    return [];
  }
  return groups
    .filter((group) => group.clientId === clientId)
    .map((group) => ({ ...group, sessionCount: matchingCount }));
}

function buildGroupedResponse(url: string): GroupedSessionsPage {
  const parsed = new URL(url, 'http://localhost');
  const clientId = parsed.searchParams.get('client_id');
  const statuses = parsed.searchParams.getAll('status');
  const recent = isRecent24hRequest(parsed);

  let groups = recent ? [...RECENT_GROUPS] : [...ACTIVE_GROUPS];
  groups = filterGroupsByClient(groups, clientId);

  if (recent && statuses.length > 0 && statuses.length < 3) {
    const sessionsByClient: Record<string, SessionItem[]> = {
      [CLIENT_A]: RECENT_SESSIONS_A,
      [CLIENT_B]: RECENT_SESSIONS_B,
    };
    if (clientId) {
      groups = filterGroupsByStatus(groups, clientId, statuses, sessionsByClient);
    } else {
      groups = groups
        .map((group) => {
          const matching = (sessionsByClient[group.clientId] ?? []).filter((session) =>
            statuses.includes(session.status),
          );
          if (matching.length === 0) {
            return null;
          }
          return { ...group, sessionCount: matching.length };
        })
        .filter((group): group is ClientSessionGroup => group !== null);
    }
  }

  return { groups, nextCursor: '' };
}

function buildFlatResponse(url: string): ClientSessionsPage {
  const parsed = new URL(url, 'http://localhost');
  const clientId = parsed.searchParams.get('client_id');
  const statuses = parsed.searchParams.getAll('status');
  const recent = isRecent24hRequest(parsed);

  const allSessions =
    clientId === CLIENT_B
      ? RECENT_SESSIONS_B
      : clientId === CLIENT_A
        ? RECENT_SESSIONS_A
        : [];

  let sessions = recent
    ? allSessions
    : allSessions.filter((session) => session.status === 'active');

  if (recent && statuses.length > 0 && statuses.length < 3) {
    sessions = sessions.filter((session) => statuses.includes(session.status));
  }

  return { sessions, nextCursor: '' };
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
          createElement(Fragment, null, createElement(LocationCapture), children),
        ),
      ),
    );
  };
}

function renderSessionsTab(initialEntry = '/sessions') {
  latestSearch = '';
  return render(<SessionsTab />, { wrapper: createWrapper(initialEntry) });
}

async function selectClientFilter(clientName: string) {
  const user = userEvent.setup();
  const select = screen.getByRole('textbox', { name: 'Client filter' });
  await user.click(select);

  const option = await waitFor(() => {
    const element = Array.from(document.querySelectorAll('[data-combobox-option]')).find(
      (node) => node.textContent === clientName,
    );
    if (!element) {
      throw new Error(`Client option not found: ${clientName}`);
    }
    return element;
  });

  await user.click(option);
}

async function selectStatusFilter(status: 'active' | 'expired' | 'revoked') {
  const user = userEvent.setup();
  const multiSelect = screen.getByRole('textbox', { name: 'Status filter' });
  await user.click(multiSelect);

  const option = await waitFor(() => {
    const element = document.querySelector(`[data-combobox-option][value="${status}"]`);
    if (!element) {
      throw new Error(`Status option not found: ${status}`);
    }
    return element;
  });

  await user.click(option);
  await user.click(screen.getByRole('heading', { name: 'Sessions' }));
}

function searchParamsFromLatestSearch(): URLSearchParams {
  return new URLSearchParams(latestSearch.startsWith('?') ? latestSearch.slice(1) : latestSearch);
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe('Sessions filters and URL sync (US7)', () => {
  beforeEach(() => {
    vi.setSystemTime(FAKE_NOW_MS);
    Element.prototype.scrollIntoView = vi.fn();

    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string) => {
        if (isGroupedSessionsRequest(url)) {
          return Promise.resolve(jsonResponse(buildGroupedResponse(url)));
        }
        if (isFlatSessionsRequest(url)) {
          return Promise.resolve(jsonResponse(buildFlatResponse(url)));
        }
        return Promise.resolve(jsonResponse({}, 404));
      }),
    );
  });

  it('narrows groups to the selected client and sets client_id in the URL', async () => {
    renderSessionsTab();

    await screen.findByRole('row', { name: /Acme Corp/ });
    expect(screen.getByRole('row', { name: /Beta Inc/ })).toBeInTheDocument();

    await selectClientFilter('Beta Inc');

    await waitFor(() => {
      expect(screen.queryByRole('row', { name: /Acme Corp/ })).not.toBeInTheDocument();
      expect(screen.getByRole('row', { name: /Beta Inc/ })).toBeInTheDocument();
    });

    await waitFor(() => {
      expect(searchParamsFromLatestSearch().get('client_id')).toBe(CLIENT_B);
    });
  });

  it('narrows recent-24h sessions by status and sets repeated status params in the URL', async () => {
    const user = userEvent.setup();
    renderSessionsTab();

    await screen.findByRole('row', { name: /Acme Corp/ });

    await user.click(screen.getByRole('radio', { name: 'Recent (24h)' }));
    await screen.findByRole('textbox', { name: 'Status filter' });

    await user.click(screen.getByRole('button', { name: /Expand Acme Corp/i }));
    expect(await screen.findByRole('row', { name: /aaaaaaaa/ })).toBeInTheDocument();
    expect(screen.getByRole('row', { name: /bbbbbbbb/ })).toBeInTheDocument();
    expect(screen.getByRole('row', { name: /cccccccc/ })).toBeInTheDocument();

    await selectStatusFilter('expired');

    await waitFor(() => {
      const params = searchParamsFromLatestSearch();
      expect(params.get('view')).toBe('recent24h');
      expect(params.getAll('status')).toEqual(['expired']);
    });

    await waitFor(() => {
      expect(screen.queryByRole('row', { name: /aaaaaaaa/ })).not.toBeInTheDocument();
      expect(screen.getByRole('row', { name: /bbbbbbbb/ })).toBeInTheDocument();
      expect(screen.queryByRole('row', { name: /cccccccc/ })).not.toBeInTheDocument();
    });

    await waitFor(() => {
      const params = searchParamsFromLatestSearch();
      expect(params.get('view')).toBe('recent24h');
      expect(params.getAll('status')).toEqual(['expired']);
    });
  });

  it('hides the status filter in the active-only view', async () => {
    renderSessionsTab();

    await screen.findByRole('row', { name: /Acme Corp/ });

    expect(screen.queryByRole('textbox', { name: 'Status filter' })).not.toBeInTheDocument();
  });

  it('restores view, client_id, and status filters from the URL on a fresh mount', async () => {
    const initialEntry =
      `/sessions?view=recent24h&client_id=${CLIENT_A}&status=expired&status=revoked`;

    renderSessionsTab(initialEntry);

    expect(screen.getByRole('radio', { name: 'Recent (24h)' })).toBeChecked();

    await waitFor(() => {
      expect(screen.getByRole('textbox', { name: 'Client filter' })).toHaveValue('Acme Corp');
    });

    await waitFor(() => {
      const statusInput = screen.getByRole('textbox', { name: 'Status filter' });
      expect(statusInput).toBeInTheDocument();
    });

    await screen.findByRole('row', { name: /Acme Corp/ });

    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: /Expand Acme Corp/i }));

    await waitFor(() => {
      expect(screen.queryByRole('row', { name: /aaaaaaaa/ })).not.toBeInTheDocument();
      expect(screen.getByRole('row', { name: /bbbbbbbb/ })).toBeInTheDocument();
      expect(screen.getByRole('row', { name: /cccccccc/ })).toBeInTheDocument();
    });

    const params = searchParamsFromLatestSearch();
    expect(params.get('view')).toBe('recent24h');
    expect(params.get('client_id')).toBe(CLIENT_A);
    expect(params.getAll('status').sort()).toEqual(['expired', 'revoked']);
  });

  it('shows an empty state when URL filters match nothing', async () => {
    renderSessionsTab(`/sessions?client_id=99999999-9999-9999-9999-999999999999`);

    expect(await screen.findByTestId('sessions-empty')).toBeInTheDocument();
    expect(screen.queryByRole('row', { name: /Acme Corp/ })).not.toBeInTheDocument();
    expect(screen.queryByRole('row', { name: /Beta Inc/ })).not.toBeInTheDocument();
  });
});
