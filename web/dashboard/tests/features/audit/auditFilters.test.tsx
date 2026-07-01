import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { cleanup, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { AuditFilters } from '../../../src/features/audit/components/AuditFilters';
import { auditFilterDefaults } from '../../../src/features/audit/filters';
import type { AuditFilter } from '../../../src/features/audit/schemas';

vi.mock('@mantine/dates', () => ({
  DateTimePicker: ({
    label,
    onChange,
  }: {
    label: string;
    value: Date | null;
    onChange(value: string | null): void;
  }) => (
    <div>
      <button type="button" onClick={() => onChange('2026-07-01T00:00:00.000Z')}>
        Set {label}
      </button>
      <button type="button" onClick={() => onChange(null)}>
        Clear {label}
      </button>
    </div>
  ),
}));

function renderFilters(overrides: Partial<AuditFilter> = {}) {
  const onChange = vi.fn();
  const filters: AuditFilter = { ...auditFilterDefaults, range: 'custom', ...overrides };
  render(
    <MantineProvider>
      <AuditFilters filters={filters} onChange={onChange} />
    </MantineProvider>,
  );
  return { onChange };
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('AuditFilters custom range picker', () => {
  it('renders the lazy-loaded DateTimePicker once the dynamic import resolves, with no fallback error', async () => {
    renderFilters();

    await waitFor(() => {
      expect(screen.getByText('Set Start')).toBeInTheDocument();
    });
    expect(screen.getByText('Set End')).toBeInTheDocument();
    expect(screen.queryByText(/date picker failed to load/i)).not.toBeInTheDocument();
  });

  it('converts a picked value into an ISO start filter update', async () => {
    const { onChange } = renderFilters();
    const user = userEvent.setup();

    await waitFor(() => {
      expect(screen.getByText('Set Start')).toBeInTheDocument();
    });
    await user.click(screen.getByText('Set Start'));

    expect(onChange).toHaveBeenCalledWith(
      expect.objectContaining({ start: '2026-07-01T00:00:00.000Z' }),
    );
  });

  it('clears the end filter to an empty string when the picker value is cleared', async () => {
    const { onChange } = renderFilters({ end: '2026-06-30T00:00:00.000Z' });
    const user = userEvent.setup();

    await waitFor(() => {
      expect(screen.getByText('Clear End')).toBeInTheDocument();
    });
    await user.click(screen.getByText('Clear End'));

    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ end: '' }));
  });

  it('does not render the custom pickers for a non-custom range preset', () => {
    renderFilters({ range: '24h' });

    expect(screen.queryByText('Set Start')).not.toBeInTheDocument();
    expect(screen.queryByText('Set End')).not.toBeInTheDocument();
  });
});
