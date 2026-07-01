import { useValidatedSWR } from '../../../lib/api/useValidatedSWR';
import type { FilterState } from '../filters';
import { clientSessionsKey } from './keys';
import { ClientSessionsPageSchema } from './schemas';

/**
 * Flat per-client session read (Risk R2 / T017 — delivered: BFF now serves
 * `GET /api/sessions?client_id=...&group=false`, see
 * specs/027-sessions-tab/contracts/sessions-consumption.md §2).
 * The `group=false` URL lives only in `clientSessionsKey` so any future
 * BFF route change touches `keys.ts` and this hook's key builder — not callers.
 */
export function useClientSessions(
  clientId: string,
  filters: FilterState,
  refreshInterval: number,
) {
  return useValidatedSWR(
    clientSessionsKey(clientId, filters),
    ClientSessionsPageSchema,
    { refreshInterval },
  );
}
