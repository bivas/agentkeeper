import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { cleanup, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { CopyableId } from '../../src/components/CopyableId';

const FULL_ID = '550e8400-e29b-41d4-a716-446655440000';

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

afterEach(() => {
  cleanup();
});

describe('CopyableId', () => {
  beforeEach(() => {
    writeTextMock.mockClear();
  });

  it('truncate renders a shortened id', () => {
    render(
      <MantineProvider>
        <CopyableId value={FULL_ID} truncate />
      </MantineProvider>,
    );

    expect(screen.getByText('550e8400…0000')).toBeInTheDocument();
    expect(screen.queryByText(FULL_ID)).not.toBeInTheDocument();
  });

  it('full variant renders the complete id', () => {
    render(
      <MantineProvider>
        <CopyableId value={FULL_ID} />
      </MantineProvider>,
    );

    expect(screen.getByText(FULL_ID)).toBeInTheDocument();
  });

  it('truncated variant copies the full value and shows copied confirmation', async () => {
    const user = userEvent.setup();

    render(
      <MantineProvider>
        <CopyableId value={FULL_ID} truncate />
      </MantineProvider>,
    );

    await user.click(screen.getByRole('button', { name: 'Copy id' }));

    expect(writeTextMock).toHaveBeenCalledWith(FULL_ID);
    await waitFor(() => {
      expect(screen.getByRole('status')).toHaveTextContent('Copied');
    });
  });

  it('full variant copies the full value and shows copied confirmation', async () => {
    const user = userEvent.setup();

    render(
      <MantineProvider>
        <CopyableId value={FULL_ID} />
      </MantineProvider>,
    );

    await user.click(screen.getByRole('button', { name: 'Copy id' }));

    expect(writeTextMock).toHaveBeenCalledWith(FULL_ID);
    await waitFor(() => {
      expect(screen.getByRole('status')).toHaveTextContent('Copied');
    });
  });
});
