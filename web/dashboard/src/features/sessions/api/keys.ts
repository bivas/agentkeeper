import dayjs from 'dayjs';

import { apiBasePath } from '../../../config/runtime';
import type { FilterState } from '../filters';
import { bucketedNowMs } from '../lib/time';
import type { SessionStatus } from './schemas';

const RECENT_VIEW_STATUSES: SessionStatus[] = ['active', 'expired', 'revoked'];

function resolveStatuses(filters: FilterState): SessionStatus[] {
  if (filters.view === 'active') {
    return ['active'];
  }

  if (filters.status.length > 0) {
    const selected = new Set(filters.status);
    return RECENT_VIEW_STATUSES.filter((status) => selected.has(status));
  }

  return RECENT_VIEW_STATUSES;
}

function buildSessionsQueryParams(
  filters: FilterState,
  overrides?: Record<string, string>,
): URLSearchParams {
  const params = new URLSearchParams();

  for (const status of resolveStatuses(filters)) {
    params.append('status', status);
  }

  if (filters.view === 'recent24h') {
    // Bucketed (not raw) "now" so the key is a pure function of
    // (filters, currentBucket) — all call sites (useSessionGroups,
    // useClientSessions, useRevoke.revalidate) agree on the same value
    // within a bucket instead of churning the SWR key on every render.
    const now = dayjs(bucketedNowMs());
    params.set('start', now.subtract(24, 'hour').toISOString());
    params.set('end', now.toISOString());
  }

  if (filters.client_id) {
    params.set('client_id', filters.client_id);
  }

  if (overrides) {
    for (const [key, value] of Object.entries(overrides)) {
      params.set(key, value);
    }
  }

  return params;
}

function sessionsUrl(params: URLSearchParams): string {
  const query = params.toString();
  return query ? `${apiBasePath}/sessions?${query}` : `${apiBasePath}/sessions`;
}

export function groupedSessionsKey(filters: FilterState): string {
  return sessionsUrl(buildSessionsQueryParams(filters));
}

export function clientSessionsKey(clientId: string, filters: FilterState): string {
  return sessionsUrl(
    buildSessionsQueryParams(filters, { client_id: clientId, group: 'false' }),
  );
}
