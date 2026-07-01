import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { Notifications } from '@mantine/notifications';
import { cleanup, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createElement, type ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { SWRConfig, mutate as globalMutate } from 'swr';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type {
  ClientSessionsPage,
  GroupedSessionsPage,
} from '../../../src/features/sessions/api/schemas';
import { SessionsTab } from '../../../src/features/sessions/SessionsTab';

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

const useSessionGroupsMock = vi.hoisted(() => vi.fn());
const useClientSessionsMock = vi.hoisted(() => vi.fn());
const groupedMutateMock = vi.hoisted(() => vi.fn());

vi.mock('../../../src/features/sessions/api/useSessionGroups', () => ({
  useSessionGroups: (filters: unknown, refreshInterval: number) => {
    useSessionGroupsMock(filters, refreshInterval);
    return {
      data: ACTIVE_ONLY_GROUPED,
      error: undefined,
      isLoading: false,
      mutate: groupedMutateMock,
    };
  },
}));

vi.mock('../../../src/features/sessions/api/useClientSessions', () => ({
  useClientSessions: (clientId: string, filters: unknown, refreshInterval: number) => {
    useClientSessionsMock(clientId, filters, refreshInterval);
    return {
      data: ACTIVE_ONLY_FLAT,
      error: undefined,
      isLoading: false,
      mutate: vi.fn(),
    };
  },
}));

vi.mock('swr', async (importOriginal) => {
  const actual = await importOriginal<typeof import('swr')>();
  return {
    ...actual,
    mutate: vi.fn(actual.mutate),
  };
});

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
  return render(createElement(SessionsTab), { wrapper: createWrapper() });
}

function latestGroupedRefreshInterval(): number | undefined {
  const calls = useSessionGroupsMock.mock.calls;
  const last = calls[calls.length - 1];
  return last?.[1] as number | undefined;
}

function latestClientRefreshInterval(): number | undefined {
  const calls = useClientSessionsMock.mock.calls;
  const last = calls[calls.length - 1];
  return last?.[2] as number | undefined;
}

const REFRESH_LABEL_TO_VALUE: Record<string, string> = {
  '5s': '5000',
  '15s': '15000',
  '30s': '30000',
  '60s': '60000',
  Manual: '0',
};

async function selectRefreshInterval(label: string) {
  const user = userEvent.setup();
  const select = screen.getByRole('textbox', { name: 'Refresh interval' });
  const value = REFRESH_LABEL_TO_VALUE[label];
  if (!value) {
    throw new Error(`Unknown refresh interval label: ${label}`);
  }

  await user.click(select);

  const option = await waitFor(() => {
    const element = document.querySelector(`[data-combobox-option][value="${value}"]`);
    if (!element) {
      throw new Error(`Refresh option not found for ${label}`);
    }
    return element;
  });

  await user.click(option);
}

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  localStorage.clear();
});

describe('Sessions refresh preference (US5)', () => {
  beforeEach(() => {
    Element.prototype.scrollIntoView = vi.fn();
    localStorage.clear();
    useSessionGroupsMock.mockClear();
    useClientSessionsMock.mockClear();
    groupedMutateMock.mockClear();
    vi.mocked(globalMutate).mockClear();
  });

  it('defaults to a 15000ms refresh interval on first load', async () => {
    renderSessionsTab();

    await screen.findByRole('row', { name: /Acme Corp/ });

    expect(latestGroupedRefreshInterval()).toBe(15000);
    expect(screen.getByRole('textbox', { name: 'Refresh interval' })).toHaveValue('15s');
  });

  it('updates useSessionGroups and useClientSessions refresh intervals when changed', async () => {
    renderSessionsTab();
    await screen.findByRole('row', { name: /Acme Corp/ });

    await selectRefreshInterval('5s');
    await waitFor(() => {
      expect(latestGroupedRefreshInterval()).toBe(5000);
    });

    await selectRefreshInterval('30s');
    await waitFor(() => {
      expect(latestGroupedRefreshInterval()).toBe(30000);
    });

    await selectRefreshInterval('60s');
    await waitFor(() => {
      expect(latestGroupedRefreshInterval()).toBe(60000);
    });

    await selectRefreshInterval('Manual');
    await waitFor(() => {
      expect(latestGroupedRefreshInterval()).toBe(0);
    });

    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: /Expand Acme Corp/i }));

    await waitFor(() => {
      expect(latestClientRefreshInterval()).toBe(0);
    });
  });

  it('persists the chosen interval to ak-sess-refresh and restores it after reload', async () => {
    const { unmount } = renderSessionsTab();
    await screen.findByRole('row', { name: /Acme Corp/ });

    await selectRefreshInterval('30s');

    await waitFor(() => {
      expect(localStorage.getItem('ak-sess-refresh')).toBe('30000');
    });

    unmount();
    cleanup();
    useSessionGroupsMock.mockClear();

    renderSessionsTab();
    await screen.findByRole('row', { name: /Acme Corp/ });

    expect(latestGroupedRefreshInterval()).toBe(30000);
    expect(screen.getByRole('textbox', { name: 'Refresh interval' })).toHaveValue('30s');
  });

  it('calls SWR mutate when Refresh is clicked in Manual mode', async () => {
    renderSessionsTab();
    await screen.findByRole('row', { name: /Acme Corp/ });

    await selectRefreshInterval('Manual');

    await waitFor(() => {
      expect(latestGroupedRefreshInterval()).toBe(0);
    });

    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Refresh' }));

    expect(globalMutate).toHaveBeenCalled();
  });
});
