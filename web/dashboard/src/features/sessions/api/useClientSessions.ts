import { useValidatedSWR } from '../../../lib/api/useValidatedSWR';
import type { FilterState } from '../filters';
import { getRefreshIntervalMs } from '../lib/refreshPreference';
import { clientSessionsKey } from './keys';
import { ClientSessionsPageSchema } from './schemas';

/**
 * Flat per-client session read (Risk R2 / T017).
 * The assumed `group=false` URL lives only in `clientSessionsKey` so a future
 * BFF route change touches `keys.ts` and this hook's key builder — not callers.
 */
export function useClientSessions(clientId: string, filters: FilterState) {
  return useValidatedSWR(
    clientSessionsKey(clientId, filters),
    ClientSessionsPageSchema,
    { refreshInterval: getRefreshIntervalMs() },
  );
}
