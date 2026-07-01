import { useValidatedSWR } from '../../lib/api/useValidatedSWR';
import type { ClientListFilters } from './filters';
import { ClientList } from './schemas';

export function buildClientsUrl(filters: ClientListFilters, cursor = ''): string {
  const params = new URLSearchParams();
  params.set('pageSize', '50');

  if (cursor) {
    params.set('cursor', cursor);
  }

  if (filters.name) {
    params.set('name', filters.name);
  }

  for (const status of filters.status) {
    params.append('status', status);
  }

  return `/api/users?${params.toString()}`;
}

export function useClients(filters: ClientListFilters, cursor = '') {
  return useValidatedSWR(buildClientsUrl(filters, cursor), ClientList);
}
