import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { Notifications } from '@mantine/notifications';
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createElement, type ReactNode } from 'react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { SWRConfig } from 'swr';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type {
  ClientSessionsPage,
  GroupedSessionsPage,
} from '../../../src/features/sessions/api/schemas';
import { SessionsTab } from '../../../src/features/sessions/SessionsTab';
import * as refreshPreference from '../../../src/features/sessions/lib/refreshPreference';
import {
  expiryCountdown,
  formatAbsolute,
  formatRelative,
} from '../../../src/features/sessions/lib/time';

const CLIENT_ID = '11111111-1111-1111-1111-111111111111';

const GROUPED_PAYLOAD: GroupedSessionsPage = {
  groups: [
    {
      clientId: CLIENT_ID,
      clientName: 'Acme Corp',
      sessionCount: 2,
      earliestCreatedAt: '2020-01-01T10:00:00.000Z',
      latestExpiresAt: '2030-06-01T10:00:00.000Z',
      latestActivityAt: '2025-06-01T15:00:00.000Z',
      latestRotationAt: '2024-06-01T14:00:00.000Z',
    },
  ],
  nextCursor: '',
};

const SESSION_WITH_PREFIX = {
  sessionId: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
  clientId: CLIENT_ID,
  status: 'active' as const,
  createdAt: '2025-01-15T08:30:00.000Z',
  expiresAt: '2025-06-01T12:05:00.000Z',
  lastActivityAt: '2025-06-01T11:00:00.000Z',
  apiKeyPrefix: 'ak_live_abc',
};

const SESSION_WITHOUT_PREFIX = {
  sessionId: 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb',
  clientId: CLIENT_ID,
  status: 'active' as const,
  createdAt: '2025-02-20T14:00:00.000Z',
  expiresAt: '2025-06-01T12:10:00.000Z',
  lastActivityAt: '2025-06-01T11:30:00.000Z',
};

const FLAT_PAYLOAD: ClientSessionsPage = {
  sessions: [SESSION_WITH_PREFIX, SESSION_WITHOUT_PREFIX],
  nextCursor: '',
};

const FAKE_NOW_MS = Date.parse('2025-06-01T12:00:00.000Z');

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

function isRevokeSessionRequest(url: string, init?: RequestInit): boolean {
  const parsed = new URL(url, 'http://localhost');
  return (
    parsed.pathname === `/api/sessions/${SESSION_WITH_PREFIX.sessionId}` &&
    init?.method === 'DELETE'
  );
}

function AuditLocationProbe() {
  const location = useLocation();
  return (
    <div data-testid="audit-location">{`${location.pathname}${location.search}`}</div>
  );
}

function TestRoutes() {
  return (
    <Routes>
      <Route path="/sessions" element={<SessionsTab />} />
      <Route path="/audit" element={<AuditLocationProbe />} />
    </Routes>
  );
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
  return render(<TestRoutes />, { wrapper: createWrapper() });
}

async function expandAndOpenDrawer(user: ReturnType<typeof userEvent.setup>) {
  await screen.findByRole('row', { name: /Acme Corp/ });
  await user.click(screen.getByRole('button', { name: /Expand Acme Corp/i }));
  const row = await screen.findByRole('row', { name: /aaaaaaaa/ });
  await user.click(row);
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe('Session drawer (US6)', () => {
  beforeEach(() => {
    vi.setSystemTime(FAKE_NOW_MS);

    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string) => {
        if (isGroupedSessionsRequest(url)) {
          return Promise.resolve(jsonResponse(GROUPED_PAYLOAD));
        }
        if (isFlatSessionsRequest(url)) {
          return Promise.resolve(jsonResponse(FLAT_PAYLOAD));
        }
        return Promise.resolve(jsonResponse({}, 404));
      }),
    );
  });

  it('opens a drawer with the full SessionItem field set when a session row is clicked', async () => {
    const user = userEvent.setup();
    renderSessionsTab();

    await expandAndOpenDrawer(user);

    const drawer = await screen.findByRole('dialog');
    const drawerScope = within(drawer);

    expect(drawerScope.getByText(SESSION_WITH_PREFIX.sessionId)).toBeInTheDocument();
    expect(drawerScope.getByText(SESSION_WITH_PREFIX.clientId)).toBeInTheDocument();
    expect(drawerScope.getByText('active')).toBeInTheDocument();
    expect(drawerScope.getByText(formatAbsolute(SESSION_WITH_PREFIX.createdAt))).toBeInTheDocument();
    expect(
      drawerScope.getByText(formatRelative(SESSION_WITH_PREFIX.createdAt, FAKE_NOW_MS)),
    ).toBeInTheDocument();
    expect(drawerScope.getByText(formatAbsolute(SESSION_WITH_PREFIX.expiresAt))).toBeInTheDocument();
    expect(
      drawerScope.getByText((content) =>
        /^\d+m \d+s$/.test(content) ||
          content === expiryCountdown(SESSION_WITH_PREFIX.expiresAt, FAKE_NOW_MS),
      ),
    ).toBeInTheDocument();
    expect(
      drawerScope.getByText(formatAbsolute(SESSION_WITH_PREFIX.lastActivityAt)),
    ).toBeInTheDocument();
    expect(drawerScope.getByText(SESSION_WITH_PREFIX.apiKeyPrefix)).toBeInTheDocument();
  });

  it('shows Revoke and View audit events controls in the drawer', async () => {
    const user = userEvent.setup();
    renderSessionsTab();

    await expandAndOpenDrawer(user);

    const drawer = await screen.findByRole('dialog');

    expect(
      within(drawer).getByRole('button', {
        name: /Revoke session aaaaaaaa/i,
      }),
    ).toBeInTheDocument();
    expect(
      within(drawer).getByRole('button', { name: /View audit events/i }),
    ).toBeInTheDocument();
  });

  it('closes the drawer (instead of leaving a stale snapshot) after a successful in-drawer revoke (F3)', async () => {
    const user = userEvent.setup();

    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string, init?: RequestInit) => {
        if (isRevokeSessionRequest(url, init)) {
          return Promise.resolve(
            jsonResponse({ sessionId: SESSION_WITH_PREFIX.sessionId, status: 'revoked' }),
          );
        }
        if (isGroupedSessionsRequest(url)) {
          return Promise.resolve(jsonResponse(GROUPED_PAYLOAD));
        }
        if (isFlatSessionsRequest(url)) {
          return Promise.resolve(jsonResponse(FLAT_PAYLOAD));
        }
        return Promise.resolve(jsonResponse({}, 404));
      }),
    );

    renderSessionsTab();

    await expandAndOpenDrawer(user);

    const drawer = await screen.findByRole('dialog', { name: 'Session detail' });
    await user.click(
      within(drawer).getByRole('button', { name: /Revoke session aaaaaaaa/i }),
    );

    const confirmDialog = await screen.findByRole('dialog', { name: 'Revoke session' });
    await user.click(within(confirmDialog).getByRole('button', { name: /^Revoke$/i }));

    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Session detail' })).not.toBeInTheDocument();
    });
  });

  it('navigates to the audit tab scoped to the session when View audit events is activated', async () => {
    const user = userEvent.setup();
    renderSessionsTab();

    await expandAndOpenDrawer(user);

    const drawer = await screen.findByRole('dialog');
    await user.click(within(drawer).getByRole('button', { name: /View audit events/i }));

    await waitFor(() => {
      expect(screen.getByTestId('audit-location')).toHaveTextContent(
        `/audit?target_id=${SESSION_WITH_PREFIX.sessionId}&target_type=session`,
      );
    });
  });

  it('shows error banner with Retry instead of stale session rows when flat read failure persists across refresh (FR-020)', async () => {
    const user = userEvent.setup();
    const intervalSpy = vi
      .spyOn(refreshPreference, 'getRefreshIntervalMs')
      .mockReturnValue(100);
    let flatCallCount = 0;

    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string) => {
        if (isGroupedSessionsRequest(url)) {
          return Promise.resolve(jsonResponse(GROUPED_PAYLOAD));
        }
        if (isFlatSessionsRequest(url)) {
          flatCallCount += 1;
          if (flatCallCount === 1) {
            return Promise.resolve(jsonResponse(FLAT_PAYLOAD));
          }
          return Promise.resolve(jsonResponse({}, 502));
        }
        return Promise.resolve(jsonResponse({}, 404));
      }),
    );

    renderSessionsTab();

    await expandAndOpenDrawer(user);

    const drawer = screen.getByRole('dialog');
    expect(within(drawer).getByText(SESSION_WITH_PREFIX.sessionId)).toBeInTheDocument();

    await waitFor(
      () => {
        expect(screen.getByTestId('sessions-error')).toBeInTheDocument();
      },
      { timeout: 3000 },
    );

    expect(screen.getByRole('button', { name: /Retry/i })).toBeInTheDocument();
    expect(screen.getByText('Failed to load sessions')).toBeInTheDocument();
    expect(screen.queryByRole('row', { name: /aaaaaaaa/ })).not.toBeInTheDocument();
    expect(screen.queryByRole('row', { name: /bbbbbbbb/ })).not.toBeInTheDocument();

    intervalSpy.mockRestore();
  });
});
