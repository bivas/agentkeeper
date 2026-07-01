import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { Notifications } from '@mantine/notifications';
import { cleanup, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createElement } from 'react';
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
} from './testUtils';

const POLL_MS = 2000;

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
    correlationId: overrides.correlationId ?? 'corr-readonly-abc123',
    metadata: overrides.metadata,
  };
}

function createTestRouter(initialEntry = '/audit') {
  return createMemoryRouter([{ path: '/audit', element: createElement(AuditPage) }], {
    initialEntries: [initialEntry],
  });
}

function renderAuditPage(initialEntry = '/audit') {
  const router = createTestRouter(initialEntry);
  return render(
    createElement(
      MantineProvider,
      null,
      createElement(Notifications),
      createElement(
        SWRConfig,
        { value: { provider: () => new Map(), dedupingInterval: 0 } },
        createElement(RouterProvider, { router }),
      ),
    ),
  );
}

function getFetchMethod(
  input: RequestInfo | URL,
  init?: RequestInit,
): string {
  if (init?.method) {
    return init.method.toUpperCase();
  }
  if (input instanceof Request) {
    return input.method.toUpperCase();
  }
  return 'GET';
}

const FORBIDDEN_METHODS = new Set(['POST', 'PUT', 'PATCH', 'DELETE']);

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
  copyMock.mockReset();
});

describe('Audit tab read-only guarantee (FR-015)', () => {
  beforeEach(() => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.stubGlobal('fetch', vi.fn());
    copyMock.mockResolvedValue(undefined);
  });

  function installAnchorSpy(): {
    clickedAnchors: HTMLAnchorElement[];
  } {
    const clickedAnchors: HTMLAnchorElement[] = [];
    const originalClick = HTMLAnchorElement.prototype.click;
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      if (this.download && this.href.includes('/api/audit/events/export')) {
        clickedAnchors.push(this);
        return;
      }
      return originalClick.call(this);
    });
    return { clickedAnchors };
  }

  it('issues only GET fetch calls across browse, drawer, group-by, live-tail, and export', async () => {
    const page1Event = makeEvent({ id: 'evt-page-1', action: 'browse.action' });
    const page2Event = makeEvent({ id: 'evt-page-2', action: 'page.two' });
    const correlatedPair = [
      makeEvent({
        id: 'evt-page-1',
        action: 'browse.action',
        correlationId: 'corr-readonly-abc123',
      }),
      makeEvent({
        id: 'evt-corr-2',
        action: 'correlated.action',
        correlationId: 'corr-readonly-abc123',
      }),
    ];
    const liveTailEvent = makeEvent({ id: 'evt-live', action: 'live.new' });

    installAuditFetchStub((url) => {
      if (url.searchParams.has('after_id')) {
        return jsonResponse({
          items: [liveTailEvent],
          next_cursor: 'marker-live-advanced',
          elapsed_ms: 3,
        });
      }
      if (url.searchParams.get('correlation_id') === 'corr-readonly-abc123') {
        return jsonResponse({ items: correlatedPair, next_cursor: '', elapsed_ms: 9 });
      }
      if (url.searchParams.get('cursor') === 'cursor-page-2') {
        return jsonResponse({
          items: [page2Event],
          next_cursor: '',
          elapsed_ms: 6,
        });
      }
      return jsonResponse({
        items: [page1Event],
        next_cursor: 'cursor-page-2',
        elapsed_ms: 12,
      });
    });

    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    renderAuditPage();

    // Browse: initial load + load more
    await waitFor(() => {
      expect(screen.getByText('browse.action')).toBeInTheDocument();
    });

    await user.click(screen.getByRole('button', { name: /load more/i }));

    await waitFor(() => {
      expect(screen.getByText('page.two')).toBeInTheDocument();
    });

    // Drawer + group by correlation
    await user.click(screen.getByRole('row', { name: /browse\.action/i }));
    await user.click(await screen.findByRole('button', { name: /group by correlation id/i }));

    await waitFor(() => {
      expect(screen.getByText('correlated.action')).toBeInTheDocument();
    });

    // Live tail
    await user.click(screen.getByRole('switch', { name: /live tail/i }));
    await vi.advanceTimersByTimeAsync(POLL_MS);

    await waitFor(() => {
      expect(screen.getByText('live.new')).toBeInTheDocument();
    });

    // Disable live tail before export so polling does not interfere with the menu
    await user.click(screen.getByRole('switch', { name: /live tail/i }));

    // Export CSV and JSONL via toolbar menu (anchor navigation, never fetch)
    vi.useRealTimers();
    const fetchCallsBeforeExport = vi.mocked(fetch).mock.calls.length;
    const { clickedAnchors } = installAnchorSpy();
    const exportUser = userEvent.setup();

    await exportUser.click(screen.getByRole('button', { name: /export/i }));
    await exportUser.click(await screen.findByText('CSV'));

    await exportUser.keyboard('{Escape}');
    await exportUser.click(screen.getByRole('button', { name: /export/i }));
    await exportUser.click(await screen.findByText('JSONL'));

    expect(vi.mocked(fetch).mock.calls.length).toBe(fetchCallsBeforeExport);

    // Every fetch call must be GET (or omit method, which defaults to GET)
    for (const call of vi.mocked(fetch).mock.calls) {
      const method = getFetchMethod(call[0] as RequestInfo | URL, call[1] as RequestInit | undefined);
      expect(method).toBe('GET');
      expect(FORBIDDEN_METHODS.has(method)).toBe(false);
    }

    // No export endpoint was fetched
    const exportFetchCalls = vi.mocked(fetch).mock.calls.filter((call) =>
      getFetchUrl(call[0] as string).includes('/api/audit/events/export'),
    );
    expect(exportFetchCalls).toHaveLength(0);

    // Export triggered anchor downloads only
    expect(clickedAnchors).toHaveLength(2);

    for (const anchor of clickedAnchors) {
      expect(anchor.download).toMatch(/^audit-\d{8}-\d{6}-(csv|jsonl)\.(csv|jsonl)$/);
      const parsed = new URL(anchor.href, 'http://localhost');
      expect(parsed.pathname).toBe('/api/audit/events/export');
      expect(parsed.searchParams.get('format')).toMatch(/^(csv|jsonl)$/);
    }

    // Sanity: browse and live-tail flows did issue GET /api/audit/events
    const eventsCalls = vi
      .mocked(fetch)
      .mock.calls.filter((call) => getFetchUrl(call[0] as string).includes(EVENTS_URL));
    expect(eventsCalls.length).toBeGreaterThan(0);
  });
});
