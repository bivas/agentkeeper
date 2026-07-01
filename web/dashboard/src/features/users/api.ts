import { apiMutate } from '../../lib/api/mutate';
import { useValidatedSWR } from '../../lib/api/useValidatedSWR';
import type { ClientListFilters } from './filters';
import { ClientCreated, ClientDetail, ClientList } from './schemas';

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

export type RegisterClientBody = {
  displayName: string;
  metadata?: Record<string, string>;
};

export function registerClient(body: RegisterClientBody) {
  return apiMutate('/api/users', {
    method: 'POST',
    body,
    schema: ClientCreated,
  });
}

export function useClientDetail(clientId: string | undefined) {
  return useValidatedSWR(clientId ? `/api/users/${clientId}` : null, ClientDetail);
}
