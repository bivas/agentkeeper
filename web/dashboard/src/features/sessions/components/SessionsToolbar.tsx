import { SegmentedControl } from '@mantine/core';

import type { FilterState } from '../filters';

type SessionsToolbarProps = {
  filters: FilterState;
  onFiltersChange: (next: Partial<FilterState>) => void;
};

export function SessionsToolbar({ filters, onFiltersChange }: SessionsToolbarProps) {
  return (
    <SegmentedControl
      aria-label="Session view"
      data={[
        { label: 'Active only', value: 'active' },
        { label: 'Recent (24h)', value: 'recent24h' },
      ]}
      value={filters.view}
      onChange={(value) => onFiltersChange({ view: value as FilterState['view'] })}
    />
  );
}
