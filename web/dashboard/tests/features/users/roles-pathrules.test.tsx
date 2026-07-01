import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { Notifications } from '@mantine/notifications';
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createMemoryRouter, RouterProvider } from 'react-router-dom';
import { SWRConfig } from 'swr';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { ClientDetailRoute } from '../../../src/features/users/ClientDetailRoute';

const CLIENT_ID = '550e8400-e29b-41d4-a716-446655440000';
const ASSIGNED_ROLE_ID = '6ba7b810-9dad-11d1-80b4-00c04fd430c8';
const VIEWER_ROLE_ID = '6ba7b811-9dad-11d1-80b4-00c04fd430c8';
const SUPERUSER_ROLE_ID = '6ba7b814-9dad-11d1-80b4-00c04fd430c8';
const PATH_RULE_ID = '6ba7b812-9dad-11d1-80b4-00c04fd430c8';
const NEW_PATH_RULE_ID = '6ba7b815-9dad-11d1-80b4-00c04fd430c8';

const ROLES_CATALOG = {
  roles: [
    { id: ASSIGNED_ROLE_ID, name: 'admin', createdAt: '2025-01-01T08:00:00Z' },
    { id: VIEWER_ROLE_ID, name: 'viewer', createdAt: '2025-01-02T08:00:00Z' },
    { id: SUPERUSER_ROLE_ID, name: 'superuser', createdAt: '2025-01-03T08:00:00Z' },
  ],
};

const CLIENT_DETAIL_WITH_ADMIN = {
  client: {
    id: CLIENT_ID,
    displayName: 'Acme Corp',
    status: 'active' as const,
    metadata: {},
    createdAt: '2025-01-15T10:00:00Z',
    updatedAt: '2025-06-01T12:00:00Z',
  },
  roles: [
    { id: ASSIGNED_ROLE_ID, name: 'admin', createdAt: '2025-02-01T08:00:00Z' },
  ],
  pathRules: [
    {
      id: PATH_RULE_ID,
      clientId: CLIENT_ID,
      pattern: '/api/**',
      patternType: 'glob',
      effect: 'allow',
      createdAt: '2025-02-02T08:00:00Z',
    },
  ],
  apiKeys: [],
  activeSessionCount: 0,
  activeSessionCountCapped: false,
};

const CLIENT_DETAIL_EMPTY_ROLES_PATHRULES = {
  ...CLIENT_DETAIL_WITH_ADMIN,
  roles: [],
  pathRules: [],
};

function jsonResponse(body: unknown, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.resolve(body),
  } as Response;
}

function noBodyResponse(status: number): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.reject(new Error('no body')),
  } as Response;
}

function renderDetail(cache: Map<unknown, unknown>, initialEntry = `/users/${CLIENT_ID}`) {
  const router = createMemoryRouter(
    [{ path: '/users/:clientId', element: <ClientDetailRoute /> }],
    { initialEntries: [initialEntry] },
  );

  return render(
    <MantineProvider>
      <Notifications />
      <SWRConfig value={{ provider: () => cache, dedupingInterval: 0 }}>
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

describe('Roles and path-rules (US5)', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn());
  });

  it('populates the assign picker from the roles catalog, not the client assigned roles', async () => {
    const user = userEvent.setup();
    const cache = new Map<unknown, unknown>();

    vi.mocked(fetch).mockImplementation(async (input) => {
      const url = String(input);

      if (url === `/api/users/${CLIENT_ID}`) {
        return jsonResponse(CLIENT_DETAIL_WITH_ADMIN);
      }

      if (url === '/api/roles') {
        return jsonResponse(ROLES_CATALOG);
      }

      throw new Error(`Unexpected fetch: ${url}`);
    });

    renderDetail(cache);

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Acme Corp' })).toBeInTheDocument();
    });

    await user.click(screen.getByRole('tab', { name: 'Roles' }));

    const picker = await screen.findByLabelText('Assign role');
    const options = within(picker).getAllByRole('option');
    const optionLabels = options.map((option) => option.textContent);
    expect(optionLabels).toContain('viewer');
    expect(optionLabels).toContain('superuser');
    expect(optionLabels).toContain('admin');
  });

  it('assigns a role and appends it to the list', async () => {
    const user = userEvent.setup();
    const cache = new Map<unknown, unknown>();
    let clientHasViewer = false;

    const fetchMock = vi.mocked(fetch);
    fetchMock.mockImplementation(async (input, init) => {
      const url = String(input);
      const method = init?.method ?? 'GET';

      if (url === `/api/users/${CLIENT_ID}` && method === 'GET') {
        const roles = clientHasViewer
          ? [
              ...CLIENT_DETAIL_WITH_ADMIN.roles,
              { id: VIEWER_ROLE_ID, name: 'viewer', createdAt: '2025-07-01T10:00:00Z' },
            ]
          : CLIENT_DETAIL_WITH_ADMIN.roles;

        return jsonResponse({ ...CLIENT_DETAIL_WITH_ADMIN, roles });
      }

      if (url === '/api/roles' && method === 'GET') {
        return jsonResponse(ROLES_CATALOG);
      }

      if (url === `/api/users/${CLIENT_ID}/roles` && method === 'POST') {
        clientHasViewer = true;
        return jsonResponse({ clientId: CLIENT_ID, roleId: VIEWER_ROLE_ID }, 201);
      }

      throw new Error(`Unexpected fetch: ${method} ${url}`);
    });

    renderDetail(cache);

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Acme Corp' })).toBeInTheDocument();
    });

    await user.click(screen.getByRole('tab', { name: 'Roles' }));

    const picker = await screen.findByLabelText('Assign role');
    await user.selectOptions(picker, VIEWER_ROLE_ID);
    await user.click(screen.getByRole('button', { name: /assign role/i }));

    await waitFor(() => {
      const panel = screen.getByRole('tabpanel');
      expect(within(panel).getByRole('cell', { name: 'viewer' })).toBeInTheDocument();
    });

    expect(fetchMock).toHaveBeenCalledWith(
      `/api/users/${CLIENT_ID}/roles`,
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ roleId: VIEWER_ROLE_ID }),
      }),
    );
  });

  it('revokes a role via ConfirmDialog and removes the row', async () => {
    const user = userEvent.setup();
    const cache = new Map<unknown, unknown>();
    let clientHasAdmin = true;

    const fetchMock = vi.mocked(fetch);
    fetchMock.mockImplementation(async (input, init) => {
      const url = String(input);
      const method = init?.method ?? 'GET';

      if (url === `/api/users/${CLIENT_ID}` && method === 'GET') {
        const roles = clientHasAdmin ? CLIENT_DETAIL_WITH_ADMIN.roles : [];
        return jsonResponse({ ...CLIENT_DETAIL_WITH_ADMIN, roles });
      }

      if (url === '/api/roles' && method === 'GET') {
        return jsonResponse(ROLES_CATALOG);
      }

      if (
        url === `/api/users/${CLIENT_ID}/roles/${ASSIGNED_ROLE_ID}` &&
        method === 'DELETE'
      ) {
        clientHasAdmin = false;
        return noBodyResponse(204);
      }

      throw new Error(`Unexpected fetch: ${method} ${url}`);
    });

    renderDetail(cache);

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Acme Corp' })).toBeInTheDocument();
    });

    await user.click(screen.getByRole('tab', { name: 'Roles' }));

    const panel = screen.getByRole('tabpanel');
    expect(within(panel).getByRole('cell', { name: 'admin' })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: /revoke role admin/i }));

    const confirmDialog = await screen.findByRole('dialog', { name: /revoke role/i });
    await user.click(within(confirmDialog).getByRole('button', { name: /^revoke$/i }));

    await waitFor(() => {
      expect(screen.getByTestId('roles-empty-state')).toBeInTheDocument();
    });

    expect(within(screen.getByRole('tabpanel')).queryByRole('cell', { name: 'admin' })).not.toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledWith(
      `/api/users/${CLIENT_ID}/roles/${ASSIGNED_ROLE_ID}`,
      { method: 'DELETE' },
    );
  });

  it('grants a path-rule by pattern and revokes it via ConfirmDialog', async () => {
    const user = userEvent.setup();
    const cache = new Map<unknown, unknown>();
    let pathRules = [...CLIENT_DETAIL_WITH_ADMIN.pathRules];

    const fetchMock = vi.mocked(fetch);
    fetchMock.mockImplementation(async (input, init) => {
      const url = String(input);
      const method = init?.method ?? 'GET';

      if (url === `/api/users/${CLIENT_ID}` && method === 'GET') {
        return jsonResponse({ ...CLIENT_DETAIL_WITH_ADMIN, pathRules });
      }

      if (url === '/api/roles' && method === 'GET') {
        return jsonResponse(ROLES_CATALOG);
      }

      if (url === `/api/users/${CLIENT_ID}/path-rules` && method === 'POST') {
        pathRules = [
          ...pathRules,
          {
            id: NEW_PATH_RULE_ID,
            clientId: CLIENT_ID,
            pattern: '/secrets/**',
            patternType: 'glob',
            effect: 'allow',
            createdAt: '2025-07-01T10:00:00Z',
          },
        ];
        return jsonResponse(pathRules[pathRules.length - 1], 201);
      }

      if (
        url === `/api/users/${CLIENT_ID}/path-rules/${PATH_RULE_ID}` &&
        method === 'DELETE'
      ) {
        pathRules = pathRules.filter((rule) => rule.id !== PATH_RULE_ID);
        return noBodyResponse(204);
      }

      throw new Error(`Unexpected fetch: ${method} ${url}`);
    });

    renderDetail(cache);

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Acme Corp' })).toBeInTheDocument();
    });

    await user.click(screen.getByRole('tab', { name: 'Path Rules' }));
    expect(screen.getByText('/api/**')).toBeInTheDocument();

    await user.type(screen.getByRole('textbox', { name: /path pattern/i }), '/secrets/**');
    await user.click(screen.getByRole('button', { name: /grant path rule/i }));

    await waitFor(() => {
      expect(screen.getByText('/secrets/**')).toBeInTheDocument();
    });

    expect(fetchMock).toHaveBeenCalledWith(
      `/api/users/${CLIENT_ID}/path-rules`,
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ pattern: '/secrets/**' }),
      }),
    );

    await user.click(screen.getByRole('button', { name: /revoke path rule \/api\/\*\*/i }));

    const confirmDialog = await screen.findByRole('dialog', { name: /revoke path rule/i });
    await user.click(within(confirmDialog).getByRole('button', { name: /^revoke$/i }));

    await waitFor(() => {
      expect(screen.queryByText('/api/**')).not.toBeInTheDocument();
    });

    expect(screen.getByText('/secrets/**')).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledWith(
      `/api/users/${CLIENT_ID}/path-rules/${PATH_RULE_ID}`,
      { method: 'DELETE' },
    );
  });

  it('renders an error state with Retry when GET /api/roles fails', async () => {
    const user = userEvent.setup();
    const cache = new Map<unknown, unknown>();
    const fetchMock = vi.mocked(fetch);
    let rolesCallCount = 0;

    fetchMock.mockImplementation(async (input) => {
      const url = String(input);

      if (url === `/api/users/${CLIENT_ID}`) {
        return jsonResponse(CLIENT_DETAIL_EMPTY_ROLES_PATHRULES);
      }

      if (url === '/api/roles') {
        rolesCallCount += 1;
        if (rolesCallCount === 1) {
          return jsonResponse({ error: 'upstream_unavailable' }, 502);
        }

        return jsonResponse(ROLES_CATALOG);
      }

      throw new Error(`Unexpected fetch: ${url}`);
    });

    renderDetail(cache);

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Acme Corp' })).toBeInTheDocument();
    });

    await user.click(screen.getByRole('tab', { name: 'Roles' }));

    await waitFor(() => {
      expect(screen.getByTestId('roles-catalog-error-state')).toBeInTheDocument();
    });

    expect(screen.queryByLabelText('Assign role')).not.toBeInTheDocument();

    await user.click(within(screen.getByTestId('roles-catalog-error-state')).getByRole('button', { name: 'Retry' }));

    await waitFor(() => {
      expect(screen.getByLabelText('Assign role')).toBeInTheDocument();
    });

    const rolesCalls = fetchMock.mock.calls.filter(([url]) => String(url) === '/api/roles');
    expect(rolesCalls).toHaveLength(2);
    expect(String(rolesCalls[0]?.[0])).toBe('/api/roles');
    expect(String(rolesCalls[1]?.[0])).toBe('/api/roles');
  });
});
