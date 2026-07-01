import { Stack, Title } from '@mantine/core';

import { useFilterState } from '../../lib/url/filterState';
import { GroupTable } from './components/GroupTable';
import { SessionsToolbar } from './components/SessionsToolbar';
import { FilterStateSchema, defaults } from './filters';

export function SessionsTab() {
  const [filters, setFilters] = useFilterState(FilterStateSchema, defaults);

  return (
    <Stack gap="md">
      <Title order={2}>Sessions</Title>
      <SessionsToolbar filters={filters} onFiltersChange={setFilters} />
      <GroupTable filters={filters} />
    </Stack>
  );
}
