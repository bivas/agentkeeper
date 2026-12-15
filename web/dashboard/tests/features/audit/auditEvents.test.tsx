import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { Notifications } from '@mantine/notifications';
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createMemoryRouter, RouterProvider } from 'react-router-dom';
import { SWRConfig } from 'swr';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import AuditPage from '../../../src/features/audit/AuditPage';
import type { AuditEvent } from '../../../src/features/audit/schemas';
import {
  EVENTS_URL,
  getFetchUrl,
  installAuditFetchStub,
  jsonResponse,
  ME_URL,
} from './testUtils';

function makeEvent(overrides: Partial<AuditEvent> & { id: string }): AuditEvent {
  return {
    id: overrides.id,
    timestamp: overrides.timestamp ?? '2026-07-01T12:00:00.000Z',
    schemaVersion: '1.0',
    action: overrides.action ?? 'secret.read',
    actor: overrides.actor ?? { id: 'actor-1', type: 'agent', name: 'Alice Agent' },
    target: overrides.target ?? { id: 'sess-1', type: 'session', name: 'Session One' },
    result: overrides.result ?? { status: 'success' },
    source: overrides.source ?? { service: 'secret-broker' },
    correlationId: overrides.correlationId ?? 'corr-abcdef123456',
    metadata: overrides.metadata,
  };
}

function createTestRouter(initialEntry = '/audit') {
  return createMemoryRouter([{ path: '/audit', element: <AuditPage /> }], {
    initialEntries: [initialEntry],
  });
}

function renderAuditPage(initialEntry = '/audit') {
  const router = createTestRouter(initialEntry);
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

describe('Audit events table', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn());
  });

  it('renders FR-007 columns for a populated response', async () => {
    installAuditFetchStub(() =>
      jsonResponse({
        items: [makeEvent({ id: 'evt-1' })],
        next_cursor: '',
        elapsed_ms: 42,
      }),
    );

    renderAuditPage();

    await waitFor(() => {
      expect(screen.getByRole('table')).toBeInTheDocument();
    });

    const row = screen.getByRole('row', { name: /secret\.read/i });
    expect(within(row).getByText('Alice Agent')).toBeInTheDocument();
    expect(within(row).getByText('agent')).toBeInTheDocument();
    expect(within(row).getByText('secret.read')).toBeInTheDocument();
    expect(within(row).getByText(/Session One|sess-1/)).toBeInTheDocument();
    expect(within(row).getByText('success')).toBeInTheDocument();
    expect(within(row).getByText(/corr-abc/)).toBeInTheDocument();
    expect(screen.getByLabelText(/copy correlation id/i)).toBeInTheDocument();
    expect(screen.getByText(/2026/)).toBeInTheDocument();
  });

  it('renders a system/client actor that omits name (backend name is omitempty)', async () => {
    installAuditFetchStub(() =>
      jsonResponse({
        items: [
          makeEvent({
            id: 'evt-no-name',
            action: 'mcp.identity.revoked',
            actor: { id: 'client-123', type: 'system' },
          }),
        ],
        next_cursor: '',
        elapsed_ms: 4,
      }),
    );

    renderAuditPage();

    await waitFor(() => {
      expect(screen.getByRole('table')).toBeInTheDocument();
    });

    expect(screen.queryByText(/Failed to load events/i)).not.toBeInTheDocument();
    const row = screen.getByRole('row', { name: /mcp\.identity\.revoked/i });
    expect(within(row).getByText('client-123')).toBeInTheDocument();
    expect(within(row).getByText('system')).toBeInTheDocument();
  });

  it('renders an event that omits correlationId (backend correlationId is omitempty)', async () => {
    installAuditFetchStub(() =>
      jsonResponse({
        items: [
          (() => {
            const event = makeEvent({ id: 'evt-no-corr', action: 'mcp.identity.revoked' });
            const withoutCorrelationId: Partial<typeof event> = { ...event };
            delete withoutCorrelationId.correlationId;
            return withoutCorrelationId as typeof event;
          })(),
        ],
        next_cursor: '',
        elapsed_ms: 4,
      }),
    );

    renderAuditPage();

    await waitFor(() => {
      expect(screen.getByRole('table')).toBeInTheDocument();
    });

    expect(screen.queryByText(/Failed to load events/i)).not.toBeInTheDocument();
    const row = screen.getByRole('row', { name: /mcp\.identity\.revoked/i });
    expect(within(row).getByText('—')).toBeInTheDocument();
  });

  it('requests only non-empty canonical filter params', async () => {
    installAuditFetchStub(() =>
      jsonResponse({ items: [], next_cursor: '', elapsed_ms: 5 }),
    );

    renderAuditPage(
      '/audit?actor_type=agent&result_status=denied&action=secret.read&target_id=sess-abc',
    );

    await waitFor(() => {
      expect(fetch).toHaveBeenCalled();
    });

    const eventsCall = vi
      .mocked(fetch)
      .mock.calls.find((call) => getFetchUrl(call[0] as string).includes(EVENTS_URL));
    const url = new URL(getFetchUrl(eventsCall![0] as string), 'http://localhost');
    expect(url.pathname).toBe(EVENTS_URL);
    expect(url.searchParams.get('actor_type')).toBe('agent');
    expect(url.searchParams.get('result_status')).toBe('denied');
    expect(url.searchParams.get('action')).toBe('secret.read');
    expect(url.searchParams.get('target_id')).toBe('sess-abc');
    expect(url.searchParams.get('page_size')).toBe('50');
    expect(url.searchParams.get('start')).toBeTruthy();
    expect(url.searchParams.get('end')).toBeTruthy();
    expect(url.searchParams.get('actor_id')).toBeNull();
    expect(url.searchParams.get('cursor')).toBeNull();
  });

  it('accumulates pages via cursor without duplicating or skipping events', async () => {
    const page1 = {
      items: [makeEvent({ id: 'evt-1', action: 'page.one' })],
      next_cursor: 'cursor-page-2',
      elapsed_ms: 10,
    };
    const page2 = {
      items: [makeEvent({ id: 'evt-2', action: 'page.two' })],
      next_cursor: '',
      elapsed_ms: 12,
    };

    installAuditFetchStub((url) => {
      const cursor = url.searchParams.get('cursor');
      if (!cursor) {
        return jsonResponse(page1);
      }
      if (cursor === 'cursor-page-2') {
        return jsonResponse(page2);
      }
      throw new Error(`unexpected cursor ${cursor}`);
    });

    const user = userEvent.setup();
    renderAuditPage();

    await waitFor(() => {
      expect(screen.getByText('page.one')).toBeInTheDocument();
    });

    await user.click(screen.getByRole('button', { name: /load more/i }));

    await waitFor(() => {
      expect(screen.getByText('page.two')).toBeInTheDocument();
    });

    const rows = screen.getAllByRole('row').slice(1);
    expect(rows).toHaveLength(2);
    expect(screen.queryByRole('button', { name: /load more/i })).not.toBeInTheDocument();

    const auditCalls = vi
      .mocked(fetch)
      .mock.calls.filter((call) => getFetchUrl(call[0] as string).includes(EVENTS_URL));
    const urls = auditCalls.map((call) =>
      new URL(getFetchUrl(call[0] as string), 'http://localhost').searchParams.get('cursor'),
    );
    expect(urls).toEqual([null, 'cursor-page-2']);
  });

  it('shows loaded count and elapsed_ms from the response', async () => {
    installAuditFetchStub(() =>
      jsonResponse({
        items: [makeEvent({ id: 'evt-1' }), makeEvent({ id: 'evt-2' })],
        next_cursor: 'more',
        elapsed_ms: 87,
      }),
    );

    renderAuditPage();

    await waitFor(() => {
      expect(screen.getByText(/2 events/i)).toBeInTheDocument();
    });
    expect(screen.getByText(/87\s*ms/i)).toBeInTheDocument();
    expect(screen.getByText(/more available/i)).toBeInTheDocument();
  });

  it('renders an explicit empty state for an empty items array', async () => {
    installAuditFetchStub(() =>
      jsonResponse({ items: [], next_cursor: '', elapsed_ms: 3 }),
    );

    renderAuditPage();

    await waitFor(() => {
      expect(screen.getByText(/no events found/i)).toBeInTheDocument();
    });
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('renders a retry-able error state on non-2xx responses', async () => {
    installAuditFetchStub(() => jsonResponse({ error: 'upstream' }, 502));

    const user = userEvent.setup();
    renderAuditPage();

    await waitFor(() => {
      expect(screen.getByRole('alert')).toBeInTheDocument();
    });

    installAuditFetchStub(() =>
      jsonResponse({
        items: [makeEvent({ id: 'evt-recovered', action: 'recovered.action' })],
        next_cursor: '',
        elapsed_ms: 9,
      }),
    );

    await user.click(screen.getByRole('button', { name: /retry/i }));

    await waitFor(() => {
      expect(screen.getByText('recovered.action')).toBeInTheDocument();
    });
    expect(vi.mocked(fetch).mock.calls.length).toBeGreaterThanOrEqual(2);
  });

  it('surfaces a warning banner when the operator identity lookup fails, without blocking the table', async () => {
    vi.mocked(fetch).mockImplementation(async (input: RequestInfo | URL) => {
      const url = new URL(getFetchUrl(input), 'http://localhost');
      if (url.pathname === ME_URL) {
        return jsonResponse({ error: 'unauthorized' }, 401);
      }
      if (url.pathname === EVENTS_URL) {
        return jsonResponse({ items: [], next_cursor: '', elapsed_ms: 3 });
      }
      return jsonResponse({ error: 'not found' }, 404);
    });

    renderAuditPage();

    await waitFor(() => {
      expect(screen.getByText(/couldn.t verify your identity/i)).toBeInTheDocument();
    });
    expect(screen.getByText(/no events found/i)).toBeInTheDocument();
  });
});
