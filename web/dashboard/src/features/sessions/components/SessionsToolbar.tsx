import { Button, Group, SegmentedControl, Select } from '@mantine/core';
import { IconRefresh } from '@tabler/icons-react';

import { liveRefreshChoicesMs } from '../../../config/runtime';
import type { FilterState } from '../filters';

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
  refreshIntervalMs: number;
  onRefreshIntervalChange: (ms: number) => void;
  onRefresh: () => void;
};

export function SessionsToolbar({
  filters,
  onFiltersChange,
  refreshIntervalMs,
  onRefreshIntervalChange,
  onRefresh,
}: SessionsToolbarProps) {
  return (
    <Group justify="space-between" align="flex-end">
      <SegmentedControl
        aria-label="Session view"
        data={[
          { label: 'Active only', value: 'active' },
          { label: 'Recent (24h)', value: 'recent24h' },
        ]}
        value={filters.view}
        onChange={(value) => onFiltersChange({ view: value as FilterState['view'] })}
      />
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
