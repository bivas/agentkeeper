import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { Notifications, notifications } from '@mantine/notifications';
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createMemoryRouter, RouterProvider } from 'react-router-dom';
import { SWRConfig } from 'swr';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import AuditPage from '../../../src/features/audit/AuditPage';
import type { AuditEvent } from '../../../src/features/audit/schemas';

const EVENTS_URL = '/api/audit/events';

const copyMock = vi.hoisted(() => vi.fn());

vi.mock('@mantine/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@mantine/hooks')>();
  return {
    ...actual,
    useClipboard: () => ({
      copy: copyMock,
      copied: false,
      reset: vi.fn(),
    }),
  };
});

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
    correlationId: overrides.correlationId ?? 'corr-pair-1234567890',
    metadata: overrides.metadata ?? { requestId: 'req-99', env: 'dev' },
  };
}

function jsonResponse(body: unknown, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.resolve(body),
  } as Response;
}

function createTestRouter(initialEntry = '/audit') {
  return createMemoryRouter([{ path: '/audit', element: <AuditPage /> }], {
    initialEntries: [initialEntry],
  });
}

function renderAuditPage(initialEntry = '/audit') {
  const router = createTestRouter(initialEntry);
  const view = render(
    <MantineProvider>
      <Notifications />
      <SWRConfig value={{ provider: () => new Map(), dedupingInterval: 0 }}>
        <RouterProvider router={router} />
      </SWRConfig>
    </MantineProvider>,
  );
  return { ...view, router };
}

function getFetchUrl(input: RequestInfo | URL): string {
  if (typeof input === 'string') {
    return input;
  }
  if (input instanceof URL) {
    return input.toString();
  }
  return input.url;
}

afterEach(() => {
  cleanup();
  notifications.clean();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  copyMock.mockReset();
});

describe('Audit event drawer', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn());
    copyMock.mockResolvedValue(undefined);
  });

  it('opens a drawer with every AuditEvent field flattened plus metadata entries', async () => {
    const event = makeEvent({ id: 'evt-drawer-1', action: 'session.create' });
    vi.mocked(fetch).mockResolvedValue(
      jsonResponse({ items: [event], next_cursor: '', elapsed_ms: 5 }),
    );

    const user = userEvent.setup();
    renderAuditPage();

    await waitFor(() => {
      expect(screen.getByText('session.create')).toBeInTheDocument();
    });

    await user.click(screen.getByRole('row', { name: /session\.create/i }));

    const drawer = await screen.findByRole('dialog');
    expect(within(drawer).getByText('evt-drawer-1')).toBeInTheDocument();
    expect(within(drawer).getByText('2026-07-01T12:00:00.000Z')).toBeInTheDocument();
    expect(within(drawer).getByText('1.0')).toBeInTheDocument();
    expect(within(drawer).getByText('session.create')).toBeInTheDocument();
    expect(within(drawer).getByText('corr-pair-1234567890')).toBeInTheDocument();
    expect(within(drawer).getByText('Alice Agent')).toBeInTheDocument();
    expect(within(drawer).getByText('agent')).toBeInTheDocument();
    expect(within(drawer).getByText('actor-1')).toBeInTheDocument();
    expect(within(drawer).getByText('Session One')).toBeInTheDocument();
    expect(within(drawer).getByText('session')).toBeInTheDocument();
    expect(within(drawer).getByText('sess-1')).toBeInTheDocument();
    expect(within(drawer).getByText('success')).toBeInTheDocument();
    expect(within(drawer).getByText('secret-broker')).toBeInTheDocument();
    expect(within(drawer).getByText('req-99')).toBeInTheDocument();
    expect(within(drawer).getByText('dev')).toBeInTheDocument();
    expect(within(drawer).getByText(/actor\.id/i)).toBeInTheDocument();
    expect(within(drawer).getByText(/metadata\.requestId/i)).toBeInTheDocument();
  });

  it('copies full event JSON via useClipboard and shows a success notification', async () => {
    const event = makeEvent({ id: 'evt-copy-1' });
    vi.mocked(fetch).mockResolvedValue(
      jsonResponse({ items: [event], next_cursor: '', elapsed_ms: 3 }),
    );
    const showSpy = vi.spyOn(notifications, 'show');

    const user = userEvent.setup();
    renderAuditPage();

    await waitFor(() => {
      expect(screen.getByText('secret.read')).toBeInTheDocument();
    });

    await user.click(screen.getByRole('row', { name: /secret\.read/i }));
    await user.click(await screen.findByRole('button', { name: /copy json/i }));

    expect(copyMock).toHaveBeenCalledWith(JSON.stringify(event, null, 2));
    expect(showSpy).toHaveBeenCalledWith(
      expect.objectContaining({
        color: 'green',
      }),
    );
  });

  it('shows a failure notification when clipboard copy rejects', async () => {
    const event = makeEvent({ id: 'evt-copy-fail' });
    vi.mocked(fetch).mockResolvedValue(
      jsonResponse({ items: [event], next_cursor: '', elapsed_ms: 3 }),
    );
    copyMock.mockRejectedValue(new Error('clipboard unavailable'));
    const showSpy = vi.spyOn(notifications, 'show');

    const user = userEvent.setup();
    renderAuditPage();

    await waitFor(() => {
      expect(screen.getByText('secret.read')).toBeInTheDocument();
    });

    await user.click(screen.getByRole('row', { name: /secret\.read/i }));
    await user.click(await screen.findByRole('button', { name: /copy json/i }));

    await waitFor(() => {
      expect(showSpy).toHaveBeenCalledWith(
        expect.objectContaining({
          color: 'red',
        }),
      );
    });
  });

  it('groups by correlation ID and surfaces the two-event operator-action pair', async () => {
    const initialEvent = makeEvent({
      id: 'evt-op-1',
      action: 'operator.approve',
      correlationId: 'corr-operator-pair',
    });
    const correlatedPair = [
      makeEvent({
        id: 'evt-op-1',
        action: 'operator.approve',
        correlationId: 'corr-operator-pair',
      }),
      makeEvent({
        id: 'evt-op-2',
        action: 'operator.audit',
        correlationId: 'corr-operator-pair',
        actor: { id: 'actor-2', type: 'operator', name: 'Bob Operator' },
      }),
    ];

    vi.mocked(fetch).mockImplementation(async (input) => {
      const url = new URL(getFetchUrl(input), 'http://localhost');
      const correlationId = url.searchParams.get('correlation_id');
      if (correlationId === 'corr-operator-pair') {
        return jsonResponse({ items: correlatedPair, next_cursor: '', elapsed_ms: 11 });
      }
      return jsonResponse({ items: [initialEvent], next_cursor: '', elapsed_ms: 4 });
    });

    const user = userEvent.setup();
    const { router } = renderAuditPage();

    await waitFor(() => {
      expect(screen.getByText('operator.approve')).toBeInTheDocument();
    });

    await user.click(screen.getByRole('row', { name: /operator\.approve/i }));
    await user.click(await screen.findByRole('button', { name: /group by correlation id/i }));

    await waitFor(() => {
      expect(router.state.location.search).toContain('correlation_id=corr-operator-pair');
    });

    await waitFor(() => {
      expect(screen.getByText('operator.audit')).toBeInTheDocument();
    });

    const rows = screen.getAllByRole('row').slice(1);
    expect(rows).toHaveLength(2);

    const auditCalls = vi
      .mocked(fetch)
      .mock.calls.filter((call) => getFetchUrl(call[0] as string).includes(EVENTS_URL));
    const groupedCall = auditCalls.find((call) => {
      const url = new URL(getFetchUrl(call[0] as string), 'http://localhost');
      return url.searchParams.get('correlation_id') === 'corr-operator-pair';
    });
    expect(groupedCall).toBeTruthy();
  });

  it('returns a single event for a correlation id with only one match', async () => {
    const soloEvent = makeEvent({
      id: 'evt-solo',
      action: 'solo.action',
      correlationId: 'corr-solo-only',
    });

    vi.mocked(fetch).mockImplementation(async (input) => {
      const url = new URL(getFetchUrl(input), 'http://localhost');
      if (url.searchParams.get('correlation_id') === 'corr-solo-only') {
        return jsonResponse({ items: [soloEvent], next_cursor: '', elapsed_ms: 2 });
      }
      return jsonResponse({ items: [soloEvent], next_cursor: '', elapsed_ms: 1 });
    });

    const user = userEvent.setup();
    renderAuditPage();

    await waitFor(() => {
      expect(screen.getByText('solo.action')).toBeInTheDocument();
    });

    await user.click(screen.getByRole('row', { name: /solo\.action/i }));
    await user.click(await screen.findByRole('button', { name: /group by correlation id/i }));

    await waitFor(() => {
      expect(screen.getByText('solo.action')).toBeInTheDocument();
    });

    const rows = screen.getAllByRole('row').slice(1);
    expect(rows).toHaveLength(1);
    expect(screen.queryByRole('alert', { name: /Failed to load events/i })).not.toBeInTheDocument();
  });

  it('shows retry-able error state when grouped re-query fails', async () => {
    const event = makeEvent({ id: 'evt-group-fail', correlationId: 'corr-fail-query' });
    let groupedAttempts = 0;

    vi.mocked(fetch).mockImplementation(async (input) => {
      const url = new URL(getFetchUrl(input), 'http://localhost');
      if (url.searchParams.get('correlation_id') === 'corr-fail-query') {
        groupedAttempts += 1;
        if (groupedAttempts === 1) {
          return jsonResponse({ error: 'upstream' }, 502);
        }
        return jsonResponse({
          items: [event],
          next_cursor: '',
          elapsed_ms: 6,
        });
      }
      return jsonResponse({ items: [event], next_cursor: '', elapsed_ms: 3 });
    });

    const user = userEvent.setup();
    renderAuditPage();

    await waitFor(() => {
      expect(screen.getByText('secret.read')).toBeInTheDocument();
    });

    await user.click(screen.getByRole('row', { name: /secret\.read/i }));
    await user.click(await screen.findByRole('button', { name: /group by correlation id/i }));

    await waitFor(() => {
      expect(screen.getByRole('alert', { name: /Failed to load events/i })).toBeInTheDocument();
    });
    expect(screen.getByRole('button', { name: /retry/i })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: /retry/i }));

    await waitFor(() => {
      expect(screen.getByRole('table')).toBeInTheDocument();
    });
    expect(groupedAttempts).toBeGreaterThanOrEqual(2);
  });

  it('copies correlation id from the table cell with a success notification', async () => {
    vi.mocked(fetch).mockResolvedValue(
      jsonResponse({
        items: [makeEvent({ id: 'evt-cid-table', correlationId: 'corr-table-copy-me' })],
        next_cursor: '',
        elapsed_ms: 1,
      }),
    );
    const showSpy = vi.spyOn(notifications, 'show');

    const user = userEvent.setup();
    renderAuditPage();

    await waitFor(() => {
      expect(screen.getByLabelText(/copy correlation id/i)).toBeInTheDocument();
    });

    await user.click(screen.getByLabelText(/copy correlation id/i));

    expect(copyMock).toHaveBeenCalledWith('corr-table-copy-me');
    expect(showSpy).toHaveBeenCalledWith(
      expect.objectContaining({
        color: 'green',
      }),
    );
  });

  it('copies correlation id from the drawer with a success notification', async () => {
    vi.mocked(fetch).mockResolvedValue(
      jsonResponse({
        items: [makeEvent({ id: 'evt-cid-drawer', correlationId: 'corr-drawer-copy-me' })],
        next_cursor: '',
        elapsed_ms: 1,
      }),
    );
    const showSpy = vi.spyOn(notifications, 'show');

    const user = userEvent.setup();
    renderAuditPage();

    await waitFor(() => {
      expect(screen.getByText('secret.read')).toBeInTheDocument();
    });

    await user.click(screen.getByRole('row', { name: /secret\.read/i }));

    const drawer = await screen.findByRole('dialog');
    await user.click(within(drawer).getByLabelText(/copy correlation id/i));

    expect(copyMock).toHaveBeenCalledWith('corr-drawer-copy-me');
    expect(showSpy).toHaveBeenCalledWith(
      expect.objectContaining({
        color: 'green',
      }),
    );
  });
});
