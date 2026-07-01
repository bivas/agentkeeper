import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { cleanup, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { ConfirmDialog } from '../../src/components/ConfirmDialog';

afterEach(() => {
  cleanup();
});

describe('ConfirmDialog', () => {
  it('confirm triggers onConfirm once', async () => {
    const user = userEvent.setup();
    const onConfirm = vi.fn();
    const onClose = vi.fn();

    render(
      <MantineProvider>
        <ConfirmDialog
          opened
          title="Revoke API key"
          message="This cannot be undone."
          confirmLabel="Revoke"
          onConfirm={onConfirm}
          onClose={onClose}
        />
      </MantineProvider>,
    );

    await user.click(screen.getByRole('button', { name: /^revoke$/i }));

    expect(onConfirm).toHaveBeenCalledTimes(1);
    expect(onClose).not.toHaveBeenCalled();
  });

  it('close triggers onClose with no action', async () => {
    const user = userEvent.setup();
    const onConfirm = vi.fn();
    const onClose = vi.fn();

    render(
      <MantineProvider>
        <ConfirmDialog
          opened
          title="Revoke API key"
          message="This cannot be undone."
          confirmLabel="Revoke"
          onConfirm={onConfirm}
          onClose={onClose}
        />
      </MantineProvider>,
    );

    await user.click(screen.getByRole('button', { name: /^cancel$/i }));

    expect(onClose).toHaveBeenCalledTimes(1);
    expect(onConfirm).not.toHaveBeenCalled();
  });
});
