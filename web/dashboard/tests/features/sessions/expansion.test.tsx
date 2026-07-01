import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { Notifications } from '@mantine/notifications';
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
import { clientSessionsKey } from '../../../src/features/sessions/api/keys';
import { GroupTable } from '../../../src/features/sessions/components/GroupTable';
import { defaults } from '../../../src/features/sessions/filters';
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

function toFetchUrl(input: RequestInfo | URL): string {
  if (typeof input === 'string') {
    return input;
  }
  if (input instanceof URL) {
    return input.href;
  }
  return input.url;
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

function renderGroupTable(refreshIntervalMs = 0) {
  return render(
    <GroupTable filters={defaults} refreshIntervalMs={refreshIntervalMs} />,
    { wrapper: createWrapper() },
  );
}

function getSessionRow(sessionId: string) {
  const row = screen.getByRole('row', { name: new RegExp(sessionId.slice(0, 8)) });
  return within(row);
}

const writeText = vi.fn();

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
  writeText.mockClear();
});

describe('GroupTable expansion (US2)', () => {
  beforeEach(() => {
    vi.setSystemTime(FAKE_NOW_MS);

    if (!('clipboard' in navigator) || !navigator.clipboard) {
      Object.defineProperty(navigator, 'clipboard', {
        configurable: true,
        writable: true,
        value: {
          writeText: vi.fn().mockResolvedValue(undefined),
        },
      });
    }

    vi.spyOn(navigator.clipboard, 'writeText').mockImplementation((text) => {
      writeText(text);
      return Promise.resolve();
    });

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

  it('renders one session row per expanded session with required fields', async () => {
    const user = userEvent.setup();
    renderGroupTable();

    await screen.findByRole('row', { name: /Acme Corp/ });
    expect(screen.queryByRole('row', { name: /aaaaaaaa/ })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: /Expand Acme Corp/i }));

    expect(await screen.findByRole('row', { name: /aaaaaaaa/ })).toBeInTheDocument();
    expect(screen.getByRole('row', { name: /bbbbbbbb/ })).toBeInTheDocument();

    const prefixedRow = getSessionRow(SESSION_WITH_PREFIX.sessionId);
    expect(prefixedRow.getByText(`${SESSION_WITH_PREFIX.sessionId.slice(0, 8)}…`)).toBeInTheDocument();
    expect(prefixedRow.getByText('active')).toBeInTheDocument();
    expect(prefixedRow.getByText(formatAbsolute(SESSION_WITH_PREFIX.createdAt))).toBeInTheDocument();
    expect(prefixedRow.getByText(formatRelative(SESSION_WITH_PREFIX.createdAt, FAKE_NOW_MS))).toBeInTheDocument();
    expect(prefixedRow.getByText(formatAbsolute(SESSION_WITH_PREFIX.expiresAt))).toBeInTheDocument();
    expect(
      prefixedRow.getByText((content) =>
        /^\d+m \d+s$/.test(content) || content === expiryCountdown(SESSION_WITH_PREFIX.expiresAt, FAKE_NOW_MS),
      ),
    ).toBeInTheDocument();
    expect(prefixedRow.getByText(formatAbsolute(SESSION_WITH_PREFIX.lastActivityAt))).toBeInTheDocument();
    expect(prefixedRow.getByText(SESSION_WITH_PREFIX.apiKeyPrefix)).toBeInTheDocument();

    const unprefixedRow = getSessionRow(SESSION_WITHOUT_PREFIX.sessionId);
    expect(unprefixedRow.getByText(formatAbsolute(SESSION_WITHOUT_PREFIX.createdAt))).toBeInTheDocument();
    expect(
      unprefixedRow.getByText((content) => /^\d+m \d+s$/.test(content)),
    ).toBeInTheDocument();
    const prefixCell = unprefixedRow.getByTestId('session-api-key-prefix');
    expect(prefixCell).toHaveTextContent('');
  });

  it('copies the raw session id via the copy affordance', async () => {
    const user = userEvent.setup();
    renderGroupTable();

    await screen.findByRole('row', { name: /Acme Corp/ });
    await user.click(screen.getByRole('button', { name: /Expand Acme Corp/i }));

    const prefixedRow = await screen.findByRole('row', { name: /aaaaaaaa/ });
    const copyButton = within(prefixedRow).getByRole('button', { name: /Copy session id/i });
    await user.click(copyButton);

    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith(SESSION_WITH_PREFIX.sessionId);
    });
  });

  it('requests the flat read with group=false when expanding', async () => {
    const user = userEvent.setup();
    renderGroupTable();

    await screen.findByRole('row', { name: /Acme Corp/ });
    await user.click(screen.getByRole('button', { name: /Expand Acme Corp/i }));

    await screen.findByRole('row', { name: /aaaaaaaa/ });

    const expectedKey = clientSessionsKey(CLIENT_ID, defaults);
    expect(vi.mocked(fetch).mock.calls.some(([url]) => url === expectedKey)).toBe(true);
  });

  it('never renders raw secret values in expanded rows', async () => {
    const user = userEvent.setup();
    renderGroupTable();

    await screen.findByRole('row', { name: /Acme Corp/ });
    await user.click(screen.getByRole('button', { name: /Expand Acme Corp/i }));

    await screen.findByRole('row', { name: /aaaaaaaa/ });

    const forbiddenPatterns = [
      /sk_live_/i,
      /secret/i,
      /token_hash/i,
      /Bearer /i,
    ];

    const container = screen.getByRole('table');
    const text = container.textContent ?? '';

    for (const pattern of forbiddenPatterns) {
      expect(text).not.toMatch(pattern);
    }

    expect(text).toContain(SESSION_WITH_PREFIX.apiKeyPrefix);
    expect(text).not.toContain('ak_live_abc_secret');
  });

  it('shows error banner with Retry instead of stale session rows when flat read failure persists across refresh (FR-020)', async () => {
    const user = userEvent.setup();
    let flatCallCount = 0;

    vi.mocked(fetch).mockImplementation((input: RequestInfo | URL) => {
      const url = toFetchUrl(input);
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
    });

    renderGroupTable(100);

    await screen.findByRole('row', { name: /Acme Corp/ });
    await user.click(screen.getByRole('button', { name: /Expand Acme Corp/i }));

    expect(await screen.findByRole('row', { name: /aaaaaaaa/ })).toBeInTheDocument();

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
  });
});
