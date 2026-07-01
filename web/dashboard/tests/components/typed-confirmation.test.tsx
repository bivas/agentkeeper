import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { cleanup, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { TypedConfirmationDialog } from '../../src/components/TypedConfirmationDialog';

afterEach(() => {
  cleanup();
});

function renderDialog(
  expected: string,
  overrides: Partial<{
    onConfirm: () => void | Promise<void>;
    onClose: () => void;
  }> = {},
) {
  const onConfirm = overrides.onConfirm ?? vi.fn();
  const onClose = overrides.onClose ?? vi.fn();

  render(
    <MantineProvider>
      <TypedConfirmationDialog
        opened
        title="Confirm action"
        expected={expected}
        prompt={`Type ${expected} to confirm`}
        confirmLabel="Confirm"
        onConfirm={onConfirm}
        onClose={onClose}
      />
    </MantineProvider>,
  );

  return { onConfirm, onClose };
}

describe('TypedConfirmationDialog', () => {
  it("keeps confirm disabled for case and trailing-space mismatches when expected='REVOKE'", async () => {
    const user = userEvent.setup();
    const { onConfirm } = renderDialog('REVOKE');

    const dialog = screen.getByRole('dialog');
    const input = within(dialog).getByRole('textbox');
    const confirmButton = within(dialog).getByRole('button', { name: /^confirm$/i });

    await user.type(input, 'revoke');
    expect(confirmButton).toBeDisabled();

    await user.clear(input);
    await user.type(input, 'REVOKE ');
    expect(confirmButton).toBeDisabled();

    await user.clear(input);
    await user.type(input, 'REVOKE');
    expect(confirmButton).toBeEnabled();

    await user.click(confirmButton);
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });

  it("enables confirm only on an exact display-name match when expected='acme corp'", async () => {
    const user = userEvent.setup();
    const { onConfirm } = renderDialog('acme corp');

    const dialog = screen.getByRole('dialog');
    const input = within(dialog).getByRole('textbox');
    const confirmButton = within(dialog).getByRole('button', { name: /^confirm$/i });

    await user.type(input, 'Acme Corp');
    expect(confirmButton).toBeDisabled();

    await user.clear(input);
    await user.type(input, 'acme corp ');
    expect(confirmButton).toBeDisabled();

    await user.clear(input);
    await user.type(input, 'acme corp');
    expect(confirmButton).toBeEnabled();

    await user.click(confirmButton);
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });
});
