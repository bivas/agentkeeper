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
const POLL_MS = 2000;
const AUTO_OFF_MS = 600_000;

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
    correlationId: overrides.correlationId ?? 'corr-live-tail-123',
    metadata: overrides.metadata,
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
  return render(
    <MantineProvider>
      <Notifications />
      <SWRConfig value={{ provider: () => new Map(), dedupingInterval: 0 }}>
        <RouterProvider router={router} />
      </SWRConfig>
    </MantineProvider>,
  );
}

function getFetchUrl(input: RequestInfo | URL): string {
  if (typeof input === 'string') {
    return input;
  }
  if (typeof input === 'URL') {
    return input.toString();
  }
  return input.url;
}

function auditFetchCalls(): string[] {
  return vi
    .mocked(fetch)
    .mock.calls.filter((call) => getFetchUrl(call[0] as string).includes(EVENTS_URL))
    .map((call) => getFetchUrl(call[0] as string));
}

function parseAuditUrl(url: string): URL {
  return new URL(url, 'http://localhost');
}

afterEach(() => {
  cleanup();
  notifications.clean();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
  copyMock.mockReset();
});

describe('Audit live tail', () => {
  beforeEach(() => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.stubGlobal('fetch', vi.fn());
    copyMock.mockResolvedValue(undefined);
  });

  it('polls with after_id on a ~2000ms interval carrying the active AuditFilter', async () => {
    const initialPage = {
      items: [makeEvent({ id: 'evt-existing', action: 'existing.action' })],
      next_cursor: 'marker-seed',
      elapsed_ms: 11,
    };

    vi.mocked(fetch).mockImplementation(async (input) => {
      const url = parseAuditUrl(getFetchUrl(input));
      if (url.searchParams.has('after_id')) {
        return jsonResponse({
          items: [makeEvent({ id: 'evt-new', action: 'new.action' })],
          next_cursor: 'marker-advanced',
          elapsed_ms: 5,
        });
      }
      return jsonResponse(initialPage);
    });

    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    renderAuditPage('/audit?actor_type=agent&result_status=denied');

    await waitFor(() => {
      expect(screen.getByText('existing.action')).toBeInTheDocument();
    });

    await user.click(screen.getByRole('switch', { name: /live tail/i }));

    expect(
      auditFetchCalls().filter((url) => parseAuditUrl(url).searchParams.has('after_id')).length,
    ).toBe(0);

    vi.advanceTimersByTime(POLL_MS);

    await waitFor(() => {
      expect(screen.getByText('new.action')).toBeInTheDocument();
    });

    const tailCalls = auditFetchCalls()
      .map((url) => parseAuditUrl(url))
      .filter((url) => url.searchParams.has('after_id'));

    expect(tailCalls.length).toBeGreaterThanOrEqual(1);
    const tailUrl = tailCalls[0]!;
    expect(tailUrl.searchParams.get('after_id')).toBe('marker-seed');
    expect(tailUrl.searchParams.get('actor_type')).toBe('agent');
    expect(tailUrl.searchParams.get('result_status')).toBe('denied');
    expect(tailUrl.searchParams.get('cursor')).toBeNull();
    expect(tailUrl.searchParams.get('start')).toBeTruthy();
    expect(tailUrl.searchParams.get('end')).toBeTruthy();

    const rows = screen.getAllByRole('row').slice(1);
    expect(within(rows[0]!).getByText('new.action')).toBeInTheDocument();
    expect(within(rows[1]!).getByText('existing.action')).toBeInTheDocument();
  });

  it('does not re-prepend an id that is already shown (dedupe backstop)', async () => {
    const existing = makeEvent({ id: 'evt-dup', action: 'dup.action' });

    vi.mocked(fetch).mockImplementation(async (input) => {
      const url = parseAuditUrl(getFetchUrl(input));
      if (url.searchParams.has('after_id')) {
        return jsonResponse({
          items: [existing],
          next_cursor: 'marker-next',
          elapsed_ms: 4,
        });
      }
      return jsonResponse({
        items: [existing],
        next_cursor: 'marker-seed',
        elapsed_ms: 6,
      });
    });

    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    renderAuditPage();

    await waitFor(() => {
      expect(screen.getByText('dup.action')).toBeInTheDocument();
    });

    await user.click(screen.getByRole('switch', { name: /live tail/i }));
    await vi.advanceTimersByTimeAsync(POLL_MS);

    await waitFor(() => {
      expect(auditFetchCalls().some((url) => parseAuditUrl(url).searchParams.has('after_id'))).toBe(
        true,
      );
    });

    const rows = screen.getAllByRole('row').slice(1);
    expect(rows).toHaveLength(1);
    expect(within(rows[0]!).getByText('dup.action')).toBeInTheDocument();
  });

  it('leaves rows and order unchanged when a poll returns no new events', async () => {
    const marker = 'marker-idle';

    vi.mocked(fetch).mockImplementation(async (input) => {
      const url = parseAuditUrl(getFetchUrl(input));
      if (url.searchParams.has('after_id')) {
        return jsonResponse({ items: [], next_cursor: marker, elapsed_ms: 2 });
      }
      return jsonResponse({
        items: [
          makeEvent({ id: 'evt-a', action: 'alpha.action' }),
          makeEvent({ id: 'evt-b', action: 'beta.action' }),
        ],
        next_cursor: marker,
        elapsed_ms: 8,
      });
    });

    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    renderAuditPage();

    await waitFor(() => {
      expect(screen.getByText('alpha.action')).toBeInTheDocument();
    });

    const orderBefore = screen
      .getAllByRole('row')
      .slice(1)
      .map((row) => within(row).getByText(/\.action$/).textContent);

    await user.click(screen.getByRole('switch', { name: /live tail/i }));
    await vi.advanceTimersByTimeAsync(POLL_MS);

    await waitFor(() => {
      expect(auditFetchCalls().some((url) => parseAuditUrl(url).searchParams.has('after_id'))).toBe(
        true,
      );
    });

    const orderAfter = screen
      .getAllByRole('row')
      .slice(1)
      .map((row) => within(row).getByText(/\.action$/).textContent);

    expect(orderAfter).toEqual(orderBefore);
    expect(screen.getAllByRole('row').slice(1)).toHaveLength(2);
  });

  it('surfaces a retry-able error on poll failure without clearing rows or stopping the interval', async () => {
    let tailPollCount = 0;

    vi.mocked(fetch).mockImplementation(async (input) => {
      const url = parseAuditUrl(getFetchUrl(input));
      if (url.searchParams.has('after_id')) {
        tailPollCount += 1;
        if (tailPollCount === 1) {
          return jsonResponse({ error: 'upstream' }, 502);
        }
        return jsonResponse({
          items: [makeEvent({ id: 'evt-recovered', action: 'recovered.tail' })],
          next_cursor: 'marker-ok',
          elapsed_ms: 3,
        });
      }
      return jsonResponse({
        items: [makeEvent({ id: 'evt-kept', action: 'kept.action' })],
        next_cursor: 'marker-seed',
        elapsed_ms: 7,
      });
    });

    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    renderAuditPage();

    await waitFor(() => {
      expect(screen.getByText('kept.action')).toBeInTheDocument();
    });

    await user.click(screen.getByRole('switch', { name: /live tail/i }));
    await vi.advanceTimersByTimeAsync(POLL_MS);

    await waitFor(() => {
      expect(screen.getByRole('alert')).toBeInTheDocument();
    });
    expect(screen.getByText('kept.action')).toBeInTheDocument();

    await vi.advanceTimersByTimeAsync(POLL_MS);

    await waitFor(() => {
      expect(screen.getByText('recovered.tail')).toBeInTheDocument();
    });
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(tailPollCount).toBeGreaterThanOrEqual(2);
  });

  it(
    'auto-disables after 600000ms and re-enable restarts the interval and window',
    async () => {
    vi.mocked(fetch).mockImplementation(async (input) => {
      const url = parseAuditUrl(getFetchUrl(input));
      if (url.searchParams.has('after_id')) {
        return jsonResponse({ items: [], next_cursor: 'marker-seed', elapsed_ms: 1 });
      }
      return jsonResponse({
        items: [makeEvent({ id: 'evt-base', action: 'base.action' })],
        next_cursor: 'marker-seed',
        elapsed_ms: 4,
      });
    });

    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    renderAuditPage();

    await waitFor(() => {
      expect(screen.getByText('base.action')).toBeInTheDocument();
    });

    const liveTailSwitch = screen.getByRole('switch', { name: /live tail/i });
    await user.click(liveTailSwitch);
    expect(liveTailSwitch).toBeChecked();

    vi.advanceTimersByTime(AUTO_OFF_MS);

    await waitFor(() => {
      expect(liveTailSwitch).not.toBeChecked();
    });

    const callsAtAutoOff = auditFetchCalls().filter((url) =>
      parseAuditUrl(url).searchParams.has('after_id'),
    ).length;

    vi.advanceTimersByTime(POLL_MS);
    expect(
      auditFetchCalls().filter((url) => parseAuditUrl(url).searchParams.has('after_id')).length,
    ).toBe(callsAtAutoOff);

    await user.click(liveTailSwitch);
    expect(liveTailSwitch).toBeChecked();

    const callsBeforeRePoll = auditFetchCalls().filter((url) =>
      parseAuditUrl(url).searchParams.has('after_id'),
    ).length;

    vi.advanceTimersByTime(POLL_MS);

    await waitFor(() => {
      expect(
        auditFetchCalls().filter((url) => parseAuditUrl(url).searchParams.has('after_id')).length,
      ).toBeGreaterThan(callsBeforeRePoll);
    });
    },
    15_000,
  );

  it('does not reset live-tail timers when opening the drawer or copying JSON', async () => {
    const event = makeEvent({ id: 'evt-drawer', action: 'drawer.action' });

    vi.mocked(fetch).mockImplementation(async (input) => {
      const url = parseAuditUrl(getFetchUrl(input));
      if (url.searchParams.has('after_id')) {
        return jsonResponse({
          items: [makeEvent({ id: 'evt-after-drawer', action: 'after.drawer' })],
          next_cursor: 'marker-post-drawer',
          elapsed_ms: 2,
        });
      }
      return jsonResponse({
        items: [event],
        next_cursor: 'marker-seed',
        elapsed_ms: 5,
      });
    });

    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    renderAuditPage();

    await waitFor(() => {
      expect(screen.getByText('drawer.action')).toBeInTheDocument();
    });

    await user.click(screen.getByRole('switch', { name: /live tail/i }));

    await vi.advanceTimersByTimeAsync(1000);
    await user.click(screen.getByRole('row', { name: /drawer\.action/i }));
    await screen.findByRole('dialog');
    await user.click(screen.getByRole('button', { name: /copy json/i }));

    await vi.advanceTimersByTimeAsync(1000);

    await waitFor(() => {
      expect(screen.getByText('after.drawer')).toBeInTheDocument();
    });

    expect(screen.getByRole('switch', { name: /live tail/i })).toBeChecked();
  });
});
