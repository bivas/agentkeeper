import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { notifications } from '@mantine/notifications';
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createMemoryRouter, RouterProvider, useParams } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { RegisterClientDialog } from '../../../src/features/users/components/RegisterClientDialog';

const NEW_CLIENT_ID = '550e8400-e29b-41d4-a716-446655440099';

const CREATED_CLIENT = {
  id: NEW_CLIENT_ID,
  displayName: 'New Client',
  status: 'active' as const,
  metadata: { env: 'staging' },
  createdAt: '2025-07-01T10:00:00Z',
  updatedAt: '2025-07-01T10:00:00Z',
};

function jsonResponse(body: unknown, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.resolve(body),
  } as Response;
}

function ClientDetailStub() {
  const { clientId } = useParams();
  return <div>Client detail {clientId}</div>;
}

function renderDialog({
  opened = true,
  onClose = vi.fn(),
  revalidate,
}: {
  opened?: boolean;
  onClose?: () => void;
  revalidate?: () => Promise<unknown>;
} = {}) {
  const router = createMemoryRouter(
    [
      {
        path: '/',
        element: (
          <RegisterClientDialog opened={opened} onClose={onClose} revalidate={revalidate} />
        ),
      },
      { path: '/users/:clientId', element: <ClientDetailStub /> },
    ],
    { initialEntries: ['/'] },
  );

  return render(
    <MantineProvider>
      <RouterProvider router={router} />
    </MantineProvider>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('Register client (US2)', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn());
  });

  it('navigates to the new client detail page on success without metadata', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse(CREATED_CLIENT, 201));

    const user = userEvent.setup();
    renderDialog();

    await user.type(screen.getByLabelText(/display name/i), 'New Client');
    await user.click(screen.getByRole('button', { name: /^register$/i }));

    await waitFor(() => {
      expect(screen.getByText(`Client detail ${NEW_CLIENT_ID}`)).toBeInTheDocument();
    });

    expect(fetch).toHaveBeenCalledWith('/api/users', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ displayName: 'New Client' }),
    });
  });

  it('includes metadata in the request and navigates on success', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse(CREATED_CLIENT, 201));

    const user = userEvent.setup();
    renderDialog();

    await user.type(screen.getByLabelText(/display name/i), 'New Client');
    await user.click(screen.getByRole('button', { name: /add metadata/i }));

    const dialog = screen.getByRole('dialog');
    const keyInputs = within(dialog).getAllByLabelText(/^key$/i);
    const valueInputs = within(dialog).getAllByLabelText(/^value$/i);

    await user.type(keyInputs[0]!, 'env');
    await user.type(valueInputs[0]!, 'staging');
    await user.click(screen.getByRole('button', { name: /^register$/i }));

    await waitFor(() => {
      expect(screen.getByText(`Client detail ${NEW_CLIENT_ID}`)).toBeInTheDocument();
    });

    expect(fetch).toHaveBeenCalledWith('/api/users', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        displayName: 'New Client',
        metadata: { env: 'staging' },
      }),
    });
  });

  it('keeps the dialog open with preserved input and shows the envelope message on rejection', async () => {
    const showSpy = vi.spyOn(notifications, 'show');
    vi.mocked(fetch).mockResolvedValue(
      jsonResponse({ error: 'validation_failed', message: 'Display name already exists' }, 400),
    );

    const onClose = vi.fn();
    const user = userEvent.setup();
    renderDialog({ onClose });

    await user.type(screen.getByLabelText(/display name/i), 'Duplicate Name');
    await user.click(screen.getByRole('button', { name: /add metadata/i }));

    const dialog = screen.getByRole('dialog');
    const keyInputs = within(dialog).getAllByLabelText(/^key$/i);
    const valueInputs = within(dialog).getAllByLabelText(/^value$/i);

    await user.type(keyInputs[0]!, 'team');
    await user.type(valueInputs[0]!, 'platform');
    await user.click(screen.getByRole('button', { name: /^register$/i }));

    await waitFor(() => {
      expect(showSpy).toHaveBeenCalledWith(
        expect.objectContaining({
          message: 'Display name already exists',
          color: 'red',
        }),
      );
    });

    expect(screen.getByRole('dialog')).toBeInTheDocument();
    expect(screen.getByLabelText(/display name/i)).toHaveValue('Duplicate Name');
    expect(within(dialog).getByLabelText(/^key$/i)).toHaveValue('team');
    expect(within(dialog).getByLabelText(/^value$/i)).toHaveValue('platform');
    expect(onClose).not.toHaveBeenCalled();
  });

  it('drops metadata rows with an empty key or empty value before sending', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse(CREATED_CLIENT, 201));

    const user = userEvent.setup();
    renderDialog();

    await user.type(screen.getByLabelText(/display name/i), 'New Client');

    await user.click(screen.getByRole('button', { name: /add metadata/i }));
    await user.click(screen.getByRole('button', { name: /add metadata/i }));
    await user.click(screen.getByRole('button', { name: /add metadata/i }));

    const dialog = screen.getByRole('dialog');
    const keyInputs = within(dialog).getAllByLabelText(/^key$/i);
    const valueInputs = within(dialog).getAllByLabelText(/^value$/i);

    await user.type(keyInputs[0]!, 'env');
    await user.type(valueInputs[0]!, 'staging');
    await user.type(valueInputs[1]!, 'orphan-value');
    await user.type(keyInputs[2]!, 'orphan-key');

    await user.click(screen.getByRole('button', { name: /^register$/i }));

    await waitFor(() => {
      expect(fetch).toHaveBeenCalled();
    });

    expect(fetch).toHaveBeenCalledWith('/api/users', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        displayName: 'New Client',
        metadata: { env: 'staging' },
      }),
    });
  });

  it('trims leading/trailing whitespace from metadata keys and values before sending', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse(CREATED_CLIENT, 201));

    const user = userEvent.setup();
    renderDialog();

    await user.type(screen.getByLabelText(/display name/i), 'New Client');
    await user.click(screen.getByRole('button', { name: /add metadata/i }));

    const dialog = screen.getByRole('dialog');
    const keyInputs = within(dialog).getAllByLabelText(/^key$/i);
    const valueInputs = within(dialog).getAllByLabelText(/^value$/i);

    await user.type(keyInputs[0]!, '  env  ');
    await user.type(valueInputs[0]!, '  staging  ');
    await user.click(screen.getByRole('button', { name: /^register$/i }));

    await waitFor(() => {
      expect(fetch).toHaveBeenCalled();
    });

    expect(fetch).toHaveBeenCalledWith('/api/users', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        displayName: 'New Client',
        metadata: { env: 'staging' },
      }),
    });
  });

  it('drops metadata rows that are whitespace-only after trimming', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse(CREATED_CLIENT, 201));

    const user = userEvent.setup();
    renderDialog();

    await user.type(screen.getByLabelText(/display name/i), 'New Client');
    await user.click(screen.getByRole('button', { name: /add metadata/i }));

    const dialog = screen.getByRole('dialog');
    const keyInputs = within(dialog).getAllByLabelText(/^key$/i);
    const valueInputs = within(dialog).getAllByLabelText(/^value$/i);

    await user.type(keyInputs[0]!, '   ');
    await user.type(valueInputs[0]!, '   ');
    await user.click(screen.getByRole('button', { name: /^register$/i }));

    await waitFor(() => {
      expect(fetch).toHaveBeenCalled();
    });

    expect(fetch).toHaveBeenCalledWith('/api/users', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ displayName: 'New Client' }),
    });
  });

  it('drops a row whose key is whitespace-only even when its value is not (and vice versa)', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse(CREATED_CLIENT, 201));

    const user = userEvent.setup();
    renderDialog();

    await user.type(screen.getByLabelText(/display name/i), 'New Client');

    await user.click(screen.getByRole('button', { name: /add metadata/i }));
    await user.click(screen.getByRole('button', { name: /add metadata/i }));

    const dialog = screen.getByRole('dialog');
    const keyInputs = within(dialog).getAllByLabelText(/^key$/i);
    const valueInputs = within(dialog).getAllByLabelText(/^value$/i);

    // Row 0: key is whitespace-only, value is real -> dropped.
    await user.type(keyInputs[0]!, '   ');
    await user.type(valueInputs[0]!, 'staging');
    // Row 1: key is real, value is whitespace-only -> dropped.
    await user.type(keyInputs[1]!, 'env');
    await user.type(valueInputs[1]!, '   ');

    await user.click(screen.getByRole('button', { name: /^register$/i }));

    await waitFor(() => {
      expect(fetch).toHaveBeenCalled();
    });

    expect(fetch).toHaveBeenCalledWith('/api/users', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ displayName: 'New Client' }),
    });
  });

  it('collapses rows whose keys collide only after trimming, keeping the last value', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse(CREATED_CLIENT, 201));

    const user = userEvent.setup();
    renderDialog();

    await user.type(screen.getByLabelText(/display name/i), 'New Client');

    await user.click(screen.getByRole('button', { name: /add metadata/i }));
    await user.click(screen.getByRole('button', { name: /add metadata/i }));

    const dialog = screen.getByRole('dialog');
    const keyInputs = within(dialog).getAllByLabelText(/^key$/i);
    const valueInputs = within(dialog).getAllByLabelText(/^value$/i);

    await user.type(keyInputs[0]!, 'env');
    await user.type(valueInputs[0]!, 'staging');
    await user.type(keyInputs[1]!, '  env  ');
    await user.type(valueInputs[1]!, 'production');

    await user.click(screen.getByRole('button', { name: /^register$/i }));

    await waitFor(() => {
      expect(fetch).toHaveBeenCalled();
    });

    expect(fetch).toHaveBeenCalledWith('/api/users', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        displayName: 'New Client',
        metadata: { env: 'production' },
      }),
    });
  });
});
