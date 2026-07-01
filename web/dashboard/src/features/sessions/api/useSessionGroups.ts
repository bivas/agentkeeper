import { useValidatedSWR } from '../../../lib/api/useValidatedSWR';
import type { FilterState } from '../filters';
import { getRefreshIntervalMs } from '../lib/refreshPreference';
import { groupedSessionsKey } from './keys';
import { GroupedSessionsPageSchema } from './schemas';

export function useSessionGroups(filters: FilterState) {
  return useValidatedSWR(groupedSessionsKey(filters), GroupedSessionsPageSchema, {
    refreshInterval: getRefreshIntervalMs(),
  });
}
