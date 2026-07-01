import { Button, Group, MultiSelect, SegmentedControl, Select } from '@mantine/core';
import { IconRefresh } from '@tabler/icons-react';

import { liveRefreshChoicesMs } from '../../../config/runtime';
import type { SessionStatus } from '../api/schemas';
import type { FilterState } from '../filters';

const STATUS_OPTIONS = [
  { value: 'active', label: 'Active' },
  { value: 'expired', label: 'Expired' },
  { value: 'revoked', label: 'Revoked' },
];

const REFRESH_OPTIONS = [
  ...liveRefreshChoicesMs.map((ms) => ({
    value: String(ms),
    label: `${ms / 1000}s`,
  })),
  { value: '0', label: 'Manual' },
];

type SessionsToolbarProps = {
  filters: FilterState;
  onFiltersChange: (next: Partial<FilterState>) => void;
  clientOptions: { value: string; label: string }[];
  refreshIntervalMs: number;
  onRefreshIntervalChange: (ms: number) => void;
  onRefresh: () => void;
};

export function SessionsToolbar({
  filters,
  onFiltersChange,
  clientOptions,
  refreshIntervalMs,
  onRefreshIntervalChange,
  onRefresh,
}: SessionsToolbarProps) {
  return (
    <Group justify="space-between" align="flex-end">
      <Group gap="sm" align="flex-end">
        <SegmentedControl
          aria-label="Session view"
          data={[
            { label: 'Active only', value: 'active' },
            { label: 'Recent (24h)', value: 'recent24h' },
          ]}
          value={filters.view}
          onChange={(value) => {
            const view = value as FilterState['view'];
            onFiltersChange(view === 'active' ? { view, status: [] } : { view });
          }}
        />
        <Select
          aria-label="Client filter"
          searchable
          clearable
          data={clientOptions}
          value={filters.client_id || null}
          onChange={(value) => onFiltersChange({ client_id: value ?? '' })}
          placeholder="All clients"
          w={220}
        />
        {filters.view === 'recent24h' && (
          <MultiSelect
            aria-label="Status filter"
            data={STATUS_OPTIONS}
            value={filters.status}
            onChange={(value) => onFiltersChange({ status: value as SessionStatus[] })}
            placeholder="All statuses"
            w={220}
          />
        )}
      </Group>
      <Group gap="sm">
        <Select
          aria-label="Refresh interval"
          data={REFRESH_OPTIONS}
          value={String(refreshIntervalMs)}
          onChange={(value) => {
            if (value !== null) {
              onRefreshIntervalChange(Number(value));
            }
          }}
          w={120}
        />
        <Button
          variant="default"
          leftSection={<IconRefresh size={16} />}
          aria-label="Refresh"
          onClick={onRefresh}
        >
          Refresh
        </Button>
      </Group>
    </Group>
  );
}
