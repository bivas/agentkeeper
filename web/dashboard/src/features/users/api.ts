import { fetcher } from '../../lib/api/fetcher';
import { apiMutate } from '../../lib/api/mutate';
import { useValidatedSWR } from '../../lib/api/useValidatedSWR';
import type { Arguments, ScopedMutator } from 'swr';
import { clientListFilterDefaults, type ClientListFilters } from './filters';
import {
  ApiKeyCreated,
  ClientCreated,
  ClientDetail,
  ClientList,
  CredentialCreated,
  PathRuleCreated,
  RoleAssignment,
  RolesCatalog,
  SessionsRevoked,
} from './schemas';

export const CLIENT_LIST_PAGE_SIZE = 50;

export type ClientListSortColumn = 'displayName' | 'status' | 'createdAt' | 'updatedAt';
export type ClientListSortDirection = 'asc' | 'desc';

export type ClientListSort = {
  sortBy: ClientListSortColumn;
  sortDir: ClientListSortDirection;
};

export type ClientListPagination =
  | { mode: 'cursor'; cursor: string }
  | { mode: 'offset'; offset: number };

export function buildClientsUrl(
  filters: ClientListFilters,
  pagination: ClientListPagination,
  sort: ClientListSort | null = null,
): string {
  const params = new URLSearchParams();
  params.set('pageSize', String(CLIENT_LIST_PAGE_SIZE));

  if (pagination.mode === 'cursor' && pagination.cursor) {
    params.set('cursor', pagination.cursor);
  }

  if (pagination.mode === 'offset' && pagination.offset > 0) {
    params.set('offset', String(pagination.offset));
  }

  if (sort) {
    params.set('sortBy', sort.sortBy);
    params.set('sortDir', sort.sortDir);
  }

  if (filters.name) {
    params.set('name', filters.name);
  }

  for (const status of filters.status) {
    params.append('status', status);
  }

  return `/api/users?${params.toString()}`;
}

export function useClients(
  filters: ClientListFilters,
  pagination: ClientListPagination,
  sort: ClientListSort | null = null,
) {
  return useValidatedSWR(buildClientsUrl(filters, pagination, sort), ClientList);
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

export type CreateApiKeyBody = {
  expiresAt?: string;
};

export function createApiKey(clientId: string, body: CreateApiKeyBody = {}) {
  return apiMutate(`/api/users/${clientId}/api-keys`, {
    method: 'POST',
    body,
    schema: ApiKeyCreated,
    sensitive: true,
  });
}

export function revokeApiKey(clientId: string, keyId: string) {
  return apiMutate(`/api/users/${clientId}/api-keys/${keyId}`, {
    method: 'DELETE',
  });
}

export function createCredential(clientId: string) {
  return apiMutate(`/api/users/${clientId}/credentials`, {
    method: 'POST',
    body: {},
    schema: CredentialCreated,
    sensitive: true,
  });
}

export function useRoles() {
  return useValidatedSWR('/api/roles', RolesCatalog);
}

export function assignRole(clientId: string, roleId: string) {
  return apiMutate(`/api/users/${clientId}/roles`, {
    method: 'POST',
    body: { roleId },
    schema: RoleAssignment,
  });
}

export function revokeRole(clientId: string, roleId: string) {
  return apiMutate(`/api/users/${clientId}/roles/${roleId}`, {
    method: 'DELETE',
  });
}

export function grantPathRule(clientId: string, pattern: string) {
  return apiMutate(`/api/users/${clientId}/path-rules`, {
    method: 'POST',
    body: { pattern },
    schema: PathRuleCreated,
  });
}

export function revokePathRule(clientId: string, ruleId: string) {
  return apiMutate(`/api/users/${clientId}/path-rules/${ruleId}`, {
    method: 'DELETE',
  });
}

export function revokeAllSessions(clientId: string) {
  return apiMutate(`/api/users/${clientId}/sessions/revoke-all`, {
    method: 'POST',
    body: {},
    schema: SessionsRevoked,
  });
}

export function deleteClient(clientId: string) {
  return apiMutate(`/api/users/${clientId}`, {
    method: 'DELETE',
  });
}

export async function revalidateClientsList(boundMutate: ScopedMutator) {
  const defaultListUrl = buildClientsUrl(clientListFilterDefaults, { mode: 'cursor', cursor: '' });

  await boundMutate(
    (key?: Arguments) => typeof key === 'string' && key.startsWith('/api/users?'),
    undefined,
    { revalidate: true },
  );

  await boundMutate(
    defaultListUrl,
    () => fetcher(defaultListUrl, ClientList),
    { revalidate: false },
  );
}
