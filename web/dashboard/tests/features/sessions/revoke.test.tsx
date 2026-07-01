import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { Notifications, notifications } from '@mantine/notifications';
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createElement, type ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { SWRConfig } from 'swr';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type {
  ClientSessionsPage,
  GroupedSessionsPage,
} from '../../../src/features/sessions/api/schemas';
import { GroupTable } from '../../../src/features/sessions/components/GroupTable';
import { defaults } from '../../../src/features/sessions/filters';

const CLIENT_ID = '11111111-1111-1111-1111-111111111111';
const SESSION_ID = 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa';
const REVOKED_COUNT = 2;
const SESSION_REVOKE_ERROR = 'Session no longer exists';
const REVOKE_ALL_ERROR = 'Permission denied to revoke sessions';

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

const FLAT_PAYLOAD: ClientSessionsPage = {
  sessions: [
    {
      sessionId: SESSION_ID,
      clientId: CLIENT_ID,
      status: 'active',
      createdAt: '2025-01-15T08:30:00.000Z',
      expiresAt: '2025-06-01T12:05:00.000Z',
      lastActivityAt: '2025-06-01T11:00:00.000Z',
    },
    {
      sessionId: 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb',
      clientId: CLIENT_ID,
      status: 'active',
      createdAt: '2025-02-20T14:00:00.000Z',
      expiresAt: '2025-06-01T12:10:00.000Z',
      lastActivityAt: '2025-06-01T11:30:00.000Z',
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

function toFetchUrl(input: RequestInfo | URL): string {
  if (typeof input === 'string') {
    return input;
  }
  if (input instanceof URL) {
    return input.href;
  }
  return input.url;
}

function isGroupedSessionsRequest(input: RequestInfo | URL): boolean {
  const parsed = new URL(toFetchUrl(input), 'http://localhost');
  return parsed.pathname.endsWith('/api/sessions') && parsed.searchParams.get('group') !== 'false';
}

function isFlatSessionsRequest(input: RequestInfo | URL): boolean {
  const parsed = new URL(toFetchUrl(input), 'http://localhost');
  return (
    parsed.pathname.endsWith('/api/sessions') &&
    parsed.searchParams.get('group') === 'false' &&
    parsed.searchParams.get('client_id') === CLIENT_ID
  );
}

function isRevokeSessionRequest(input: RequestInfo | URL, init?: RequestInit): boolean {
  const parsed = new URL(toFetchUrl(input), 'http://localhost');
  return parsed.pathname === `/api/sessions/${SESSION_ID}` && init?.method === 'DELETE';
}

function isRevokeAllRequest(input: RequestInfo | URL, init?: RequestInit): boolean {
  const parsed = new URL(toFetchUrl(input), 'http://localhost');
  return (
    parsed.pathname === `/api/users/${CLIENT_ID}/sessions/revoke-all` && init?.method === 'POST'
  );
}

function createWrapper(initialEntry = '/sessions', isolatedCache = true) {
  const swrValue = isolatedCache
    ? { provider: () => new Map(), dedupingInterval: 0 }
    : { dedupingInterval: 0, revalidateOnFocus: false };

  return function Wrapper({ children }: { children: ReactNode }) {
    return createElement(
      MantineProvider,
      null,
      createElement(Notifications),
      createElement(
        MemoryRouter,
        { initialEntries: [initialEntry] },
        createElement(SWRConfig, { value: swrValue }, children),
      ),
    );
  };
}

function renderGroupTable(isolatedCache = true) {
  return render(<GroupTable filters={defaults} refreshIntervalMs={0} />, {
    wrapper: createWrapper('/sessions', isolatedCache),
  });
}

function getGroupRow(clientName: string) {
  const row = screen.getByRole('row', { name: new RegExp(clientName) });
  return within(row);
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe('Session revoke (US3 happy path)', () => {
  beforeEach(() => {
    vi.spyOn(notifications, 'show');

    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string, init?: RequestInit) => {
        if (isRevokeSessionRequest(url, init)) {
          return Promise.resolve(
            jsonResponse({ sessionId: SESSION_ID, status: 'revoked' }),
          );
        }
        if (isRevokeAllRequest(url, init)) {
          return Promise.resolve(
            jsonResponse({ clientId: CLIENT_ID, revokedCount: REVOKED_COUNT }),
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
  });

  it('requires explicit confirm before single-session revoke fires DELETE', async () => {
    const user = userEvent.setup();
    renderGroupTable();

    await screen.findByRole('row', { name: /Acme Corp/ });
    await user.click(screen.getByRole('button', { name: /Expand Acme Corp/i }));

    const sessionRow = await screen.findByRole('row', { name: /aaaaaaaa/ });
    await user.click(within(sessionRow).getByRole('button', { name: /Revoke session/i }));

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('button', { name: /^Revoke$/i })).toBeInTheDocument();

    expect(
      vi.mocked(fetch).mock.calls.filter(([url, init]) => isRevokeSessionRequest(url, init)),
    ).toHaveLength(0);

    await user.click(within(dialog).getByRole('button', { name: /^Revoke$/i }));

    await waitFor(() => {
      expect(
        vi.mocked(fetch).mock.calls.filter(([url, init]) => isRevokeSessionRequest(url, init)),
      ).toHaveLength(1);
    });

    expect(notifications.show).toHaveBeenCalledWith(
      expect.objectContaining({
        color: 'green',
      }),
    );
  });

  it('keeps revoke-all confirm disabled until typed text exactly matches client name', async () => {
    const user = userEvent.setup();
    renderGroupTable();

    await screen.findByRole('row', { name: /Acme Corp/ });

    const groupRow = getGroupRow('Acme Corp');
    await user.click(groupRow.getByRole('button', { name: /Revoke all sessions for Acme Corp/i }));

    const dialog = await screen.findByRole('dialog');
    const confirmButton = within(dialog).getByRole('button', { name: /^Revoke all$/i });
    const input = within(dialog).getByRole('textbox');

    expect(confirmButton).toBeDisabled();

    await user.type(input, 'acme corp');
    expect(confirmButton).toBeDisabled();

    await user.clear(input);
    await user.type(input, 'Acme Corp ');
    expect(confirmButton).toBeDisabled();

    await user.clear(input);
    await user.type(input, 'Acme Corp');
    expect(confirmButton).toBeEnabled();

    expect(
      vi.mocked(fetch).mock.calls.filter(([url, init]) => isRevokeAllRequest(url, init)),
    ).toHaveLength(0);

    await user.click(confirmButton);

    await waitFor(() => {
      expect(
        vi.mocked(fetch).mock.calls.filter(([url, init]) => isRevokeAllRequest(url, init)),
      ).toHaveLength(1);
    });

    expect(notifications.show).toHaveBeenCalledWith(
      expect.objectContaining({
        message: `Revoked ${REVOKED_COUNT} sessions`,
        color: 'green',
      }),
    );
  });
});

describe('Session revoke failure path (US8)', () => {
  beforeEach(() => {
    vi.spyOn(notifications, 'show');
  });

  it('shows failure notification, keeps active state, and revalidates grouped + flat reads on single-session revoke failure', async () => {
    let groupedFetchCount = 0;
    let flatFetchCount = 0;

    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string, init?: RequestInit) => {
        if (isRevokeSessionRequest(url, init)) {
          return Promise.resolve(
            jsonResponse({ error: 'not_found', message: SESSION_REVOKE_ERROR }, 404),
          );
        }
        if (isGroupedSessionsRequest(url)) {
          groupedFetchCount += 1;
          return Promise.resolve(jsonResponse(GROUPED_PAYLOAD));
        }
        if (isFlatSessionsRequest(url)) {
          flatFetchCount += 1;
          return Promise.resolve(jsonResponse(FLAT_PAYLOAD));
        }
        return Promise.resolve(jsonResponse({}, 404));
      }),
    );

    const user = userEvent.setup();
    renderGroupTable(false);

    await screen.findByRole('row', { name: /Acme Corp/ });
    await user.click(screen.getByRole('button', { name: /Expand Acme Corp/i }));

    const sessionRow = await screen.findByRole('row', { name: /aaaaaaaa/ });
    expect(within(sessionRow).getByText('active')).toBeInTheDocument();

    const groupedAfterExpand = groupedFetchCount;
    const flatAfterExpand = flatFetchCount;
    expect(flatAfterExpand).toBeGreaterThanOrEqual(1);

    await user.click(within(sessionRow).getByRole('button', { name: /Revoke session/i }));

    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: /^Revoke$/i }));

    await waitFor(() => {
      expect(notifications.show).toHaveBeenCalledWith(
        expect.objectContaining({
          message: SESSION_REVOKE_ERROR,
          color: 'red',
        }),
      );
    });

    expect(notifications.show).not.toHaveBeenCalledWith(
      expect.objectContaining({
        message: 'Session revoked',
        color: 'green',
      }),
    );

    await waitFor(() => {
      expect(groupedFetchCount).toBeGreaterThan(groupedAfterExpand);
      expect(flatFetchCount).toBeGreaterThan(flatAfterExpand);
    });

    const sessionRowAfter = screen.getByRole('row', { name: /aaaaaaaa/ });
    expect(within(sessionRowAfter).getByText('active')).toBeInTheDocument();
    expect(within(sessionRowAfter).queryByText('revoked')).not.toBeInTheDocument();
    expect(screen.getByRole('dialog')).toBeInTheDocument();
  });

  it('shows failure notification, keeps group state, and revalidates grouped read on revoke-all failure', async () => {
    let groupedFetchCount = 0;

    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string, init?: RequestInit) => {
        if (isRevokeAllRequest(url, init)) {
          return Promise.resolve(
            jsonResponse({ error: 'forbidden', message: REVOKE_ALL_ERROR }, 403),
          );
        }
        if (isGroupedSessionsRequest(url)) {
          groupedFetchCount += 1;
          return Promise.resolve(jsonResponse(GROUPED_PAYLOAD));
        }
        if (isFlatSessionsRequest(url)) {
          return Promise.resolve(jsonResponse(FLAT_PAYLOAD));
        }
        return Promise.resolve(jsonResponse({}, 404));
      }),
    );

    const user = userEvent.setup();
    renderGroupTable(false);

    await screen.findByRole('row', { name: /Acme Corp/ });

    const groupedBeforeRevoke = groupedFetchCount;

    const groupRow = getGroupRow('Acme Corp');
    await user.click(groupRow.getByRole('button', { name: /Revoke all sessions for Acme Corp/i }));

    const dialog = await screen.findByRole('dialog');
    const confirmButton = within(dialog).getByRole('button', { name: /^Revoke all$/i });
    await user.type(within(dialog).getByRole('textbox'), 'Acme Corp');
    await user.click(confirmButton);

    await waitFor(() => {
      expect(notifications.show).toHaveBeenCalledWith(
        expect.objectContaining({
          message: REVOKE_ALL_ERROR,
          color: 'red',
        }),
      );
    });

    expect(notifications.show).not.toHaveBeenCalledWith(
      expect.objectContaining({
        message: expect.stringMatching(/^Revoked \d+ sessions$/),
        color: 'green',
      }),
    );

    await waitFor(() => {
      expect(groupedFetchCount).toBeGreaterThan(groupedBeforeRevoke);
    });

    expect(screen.getByRole('row', { name: /Acme Corp/ })).toBeInTheDocument();
    expect(screen.getByRole('dialog')).toBeInTheDocument();
  });
});
