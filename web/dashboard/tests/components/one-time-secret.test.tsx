import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { cleanup, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ComponentProps } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { OneTimeSecretDialog } from '../../src/components/OneTimeSecretDialog';

const RAW_SECRET = 'ak_live_super_secret_key_value_12345';

const writeTextMock = vi.hoisted(() => vi.fn().mockResolvedValue(undefined));

vi.mock('@mantine/hooks', async (importOriginal) => {
  const React = await import('react');
  const actual = await importOriginal<typeof import('@mantine/hooks')>();

  return {
    ...actual,
    useClipboard: (options: { timeout?: number } = {}) => {
      const [copied, setCopied] = React.useState(false);

      const copy = React.useCallback((value: string) => {
        writeTextMock(value);
        setCopied(true);
        window.setTimeout(() => setCopied(false), options.timeout ?? 2000);
      }, [options.timeout]);

      return {
        copy,
        copied,
        reset: () => setCopied(false),
        error: null,
      };
    },
  };
});

function renderDialog(
  props: Partial<ComponentProps<typeof OneTimeSecretDialog>> = {},
) {
  const onDone = vi.fn();

  render(
    <MantineProvider>
      <OneTimeSecretDialog
        opened
        kind="apiKey"
        secret={RAW_SECRET}
        onDone={onDone}
        {...props}
      />
    </MantineProvider>,
  );

  return { onDone };
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('OneTimeSecretDialog', () => {
  beforeEach(() => {
    writeTextMock.mockClear();
  });

  it('shows the secret once with Done disabled until acknowledged', () => {
    renderDialog();

    expect(screen.getByText(RAW_SECRET)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /^done$/i })).toBeDisabled();
    expect(screen.getByRole('checkbox', { name: /i have saved this key/i })).not.toBeChecked();
  });

  it('enables Done after acknowledgment and calls onDone when clicked', async () => {
    const user = userEvent.setup();
    const { onDone } = renderDialog();

    await user.click(screen.getByRole('checkbox', { name: /i have saved this key/i }));
    const doneButton = screen.getByRole('button', { name: /^done$/i });
    expect(doneButton).toBeEnabled();

    await user.click(doneButton);
    expect(onDone).toHaveBeenCalledTimes(1);
  });

  it('uses credential copy for credential kind', async () => {
    const user = userEvent.setup();
    const { onDone } = renderDialog({ kind: 'credential' });

    expect(screen.getByRole('checkbox', { name: /i have saved this secret/i })).toBeInTheDocument();

    await user.click(screen.getByRole('checkbox', { name: /i have saved this secret/i }));
    await user.click(screen.getByRole('button', { name: /^done$/i }));
    expect(onDone).toHaveBeenCalledTimes(1);
  });

  it('does not close on Escape or backdrop click while unacknowledged', async () => {
    const user = userEvent.setup();
    const { onDone } = renderDialog();

    await user.keyboard('{Escape}');
    expect(screen.getByRole('dialog')).toBeInTheDocument();
    expect(onDone).not.toHaveBeenCalled();

    const backdrop = document.querySelector('.mantine-Modal-overlay');
    if (backdrop) {
      await user.click(backdrop);
    }

    expect(screen.getByRole('dialog')).toBeInTheDocument();
    expect(onDone).not.toHaveBeenCalled();
  });

  it('copies the raw value without logging it', async () => {
    const user = userEvent.setup();
    const consoleErrorSpy = vi.spyOn(console, 'error').mockImplementation(() => {});
    const consoleLogSpy = vi.spyOn(console, 'log').mockImplementation(() => {});

    renderDialog();

    await user.click(screen.getByRole('button', { name: /copy/i }));

    expect(writeTextMock).toHaveBeenCalledWith(RAW_SECRET);

    for (const call of [...consoleErrorSpy.mock.calls, ...consoleLogSpy.mock.calls]) {
      const serialized = JSON.stringify(call);
      expect(serialized).not.toContain(RAW_SECRET);
    }
  });
});
