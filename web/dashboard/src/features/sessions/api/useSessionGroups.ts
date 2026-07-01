import { useValidatedSWR } from '../../../lib/api/useValidatedSWR';
import type { FilterState } from '../filters';
import { groupedSessionsKey } from './keys';
import { GroupedSessionsPageSchema } from './schemas';

export function useSessionGroups(filters: FilterState, refreshInterval: number) {
  return useValidatedSWR(groupedSessionsKey(filters), GroupedSessionsPageSchema, {
    refreshInterval,
  });
}
