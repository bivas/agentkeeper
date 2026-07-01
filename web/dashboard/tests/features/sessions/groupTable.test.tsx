import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { Notifications } from '@mantine/notifications';
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import { createElement, type ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { SWRConfig } from 'swr';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { GroupTable } from '../../../src/features/sessions/components/GroupTable';
import { defaults } from '../../../src/features/sessions/filters';
import { formatAbsolute, formatRelative } from '../../../src/features/sessions/lib/time';
import type { GroupedSessionsPage } from '../../../src/features/sessions/api/schemas';

const MULTI_CLIENT_PAYLOAD: GroupedSessionsPage = {
  groups: [
    {
      clientId: '11111111-1111-1111-1111-111111111111',
      clientName: 'Acme Corp',
      sessionCount: 3,
      earliestCreatedAt: '2020-01-01T10:00:00.000Z',
      latestExpiresAt: '2030-06-01T10:00:00.000Z',
      latestActivityAt: '2025-06-01T15:00:00.000Z',
      latestRotationAt: '2024-06-01T14:00:00.000Z',
    },
    {
      clientId: '22222222-2222-2222-2222-222222222222',
      clientName: 'Beta Inc',
      sessionCount: 1,
      earliestCreatedAt: '2021-03-15T08:00:00.000Z',
      latestExpiresAt: '2029-09-20T18:00:00.000Z',
      latestActivityAt: '2025-12-10T12:00:00.000Z',
      latestRotationAt: '2019-05-01T09:00:00.000Z',
    },
  ],
  nextCursor: '',
};

const EMPTY_PAYLOAD: GroupedSessionsPage = {
  groups: [],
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

function getGroupRow(clientName: string) {
  const row = screen.getByRole('row', { name: new RegExp(clientName) });
  return within(row);
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('GroupTable (US1)', () => {
  beforeEach(() => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string) => {
        if (url.includes('/api/sessions')) {
          return Promise.resolve(jsonResponse(MULTI_CLIENT_PAYLOAD));
        }
        return Promise.resolve(jsonResponse({}, 404));
      }),
    );
  });

  it('renders one row per client with aggregate fields', async () => {
    renderGroupTable();

    const acme = MULTI_CLIENT_PAYLOAD.groups[0];
    const beta = MULTI_CLIENT_PAYLOAD.groups[1];

    expect(await screen.findByRole('row', { name: /Acme Corp/ })).toBeInTheDocument();
    expect(screen.getByRole('row', { name: /Beta Inc/ })).toBeInTheDocument();

    const acmeRow = getGroupRow('Acme Corp');
    expect(acmeRow.getByText(acme.clientName)).toBeInTheDocument();
    expect(acmeRow.getByText(acme.clientId)).toBeInTheDocument();
    expect(acmeRow.getByText(String(acme.sessionCount))).toBeInTheDocument();
    expect(acmeRow.getByText(formatAbsolute(acme.earliestCreatedAt))).toBeInTheDocument();
    expect(acmeRow.getByText(formatRelative(acme.earliestCreatedAt))).toBeInTheDocument();
    expect(acmeRow.getByText(formatAbsolute(acme.latestExpiresAt))).toBeInTheDocument();
    expect(acmeRow.getByText(formatRelative(acme.latestExpiresAt))).toBeInTheDocument();
    expect(acmeRow.getByText(formatAbsolute(acme.latestActivityAt))).toBeInTheDocument();
    expect(acmeRow.getByText(formatRelative(acme.latestActivityAt))).toBeInTheDocument();

    const betaRow = getGroupRow('Beta Inc');
    expect(betaRow.getByText(beta.clientName)).toBeInTheDocument();
    expect(betaRow.getByText(beta.clientId)).toBeInTheDocument();
    expect(betaRow.getByText(String(beta.sessionCount))).toBeInTheDocument();
    expect(betaRow.getByText(formatAbsolute(beta.earliestCreatedAt))).toBeInTheDocument();
    expect(betaRow.getByText(formatRelative(beta.earliestCreatedAt))).toBeInTheDocument();
    expect(betaRow.getByText(formatAbsolute(beta.latestExpiresAt))).toBeInTheDocument();
    expect(betaRow.getByText(formatRelative(beta.latestExpiresAt))).toBeInTheDocument();
    expect(betaRow.getByText(formatAbsolute(beta.latestActivityAt))).toBeInTheDocument();
    expect(betaRow.getByText(formatRelative(beta.latestActivityAt))).toBeInTheDocument();
  });

  it('shows latestRotationAt only when sessionCount > 1', async () => {
    renderGroupTable();

    const acme = MULTI_CLIENT_PAYLOAD.groups[0];
    const beta = MULTI_CLIENT_PAYLOAD.groups[1];

    await screen.findByRole('row', { name: /Acme Corp/ });

    const acmeRow = getGroupRow('Acme Corp');
    expect(acmeRow.getByText(formatAbsolute(acme.latestRotationAt))).toBeInTheDocument();
    expect(acmeRow.getByText(formatRelative(acme.latestRotationAt))).toBeInTheDocument();

    const betaRow = getGroupRow('Beta Inc');
    expect(betaRow.queryByText(formatAbsolute(beta.latestRotationAt))).not.toBeInTheDocument();
    expect(betaRow.queryByText(formatRelative(beta.latestRotationAt))).not.toBeInTheDocument();
  });

  it('renders an explicit empty state when groups is empty', async () => {
    vi.mocked(fetch).mockImplementation((input: RequestInfo | URL) => {
      const url = toFetchUrl(input);
      if (url.includes('/api/sessions')) {
        return Promise.resolve(jsonResponse(EMPTY_PAYLOAD));
      }
      return Promise.resolve(jsonResponse({}, 404));
    });

    renderGroupTable();

    expect(await screen.findByText('No active sessions')).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('shows error banner with Retry instead of stale groups when load failure persists across refresh (FR-020)', async () => {
    let groupedCallCount = 0;
    vi.mocked(fetch).mockImplementation((input: RequestInfo | URL) => {
      const url = toFetchUrl(input);
      if (url.includes('/api/sessions')) {
        groupedCallCount += 1;
        if (groupedCallCount === 1) {
          return Promise.resolve(jsonResponse(MULTI_CLIENT_PAYLOAD));
        }
        return Promise.resolve(jsonResponse({}, 502));
      }
      return Promise.resolve(jsonResponse({}, 404));
    });

    renderGroupTable(100);

    expect(await screen.findByRole('row', { name: /Acme Corp/ })).toBeInTheDocument();

    await waitFor(
      () => {
        expect(screen.getByTestId('sessions-error')).toBeInTheDocument();
      },
      { timeout: 3000 },
    );

    expect(screen.getByRole('button', { name: /Retry/i })).toBeInTheDocument();
    expect(screen.getByText('Failed to load sessions')).toBeInTheDocument();
    expect(screen.queryByRole('row', { name: /Acme Corp/ })).not.toBeInTheDocument();
    expect(screen.queryByRole('row', { name: /Beta Inc/ })).not.toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });
});
