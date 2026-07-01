import { Stack, Title } from '@mantine/core';

import { useFilterState } from '../../lib/url/filterState';
import { GroupTable } from './components/GroupTable';
import { FilterStateSchema, defaults } from './filters';

export function SessionsTab() {
  const [filters] = useFilterState(FilterStateSchema, defaults);

  return (
    <Stack gap="md">
      <Title order={2}>Sessions</Title>
      <GroupTable filters={filters} />
    </Stack>
  );
}
