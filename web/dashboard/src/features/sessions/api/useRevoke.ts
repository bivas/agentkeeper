import { notifications } from '@mantine/notifications';
import { useCallback } from 'react';
import { mutate } from 'swr';

import { apiBasePath } from '../../../config/runtime';
import { ApiError } from '../../../lib/api/errors';
import { apiMutate } from '../../../lib/api/mutation';
import type { FilterState } from '../filters';
import { clientSessionsKey, groupedSessionsKey } from './keys';
import { RevokeAllResultSchema, RevokeSessionResultSchema } from './schemas';

export function useRevoke(filters: FilterState) {
  const revalidate = useCallback(
    async (clientId?: string) => {
      await mutate(groupedSessionsKey(filters));
      if (clientId) {
        await mutate(clientSessionsKey(clientId, filters));
      }
    },
    [filters],
  );

  const session = useCallback(
    async (sessionId: string, clientId: string) => {
      try {
        await apiMutate(
          `${apiBasePath}/sessions/${sessionId}`,
          { method: 'DELETE' },
          RevokeSessionResultSchema,
        );
        notifications.show({
          title: 'Success',
          message: 'Session revoked',
          color: 'green',
        });
        await revalidate(clientId);
      } catch (error) {
        const message =
          error instanceof ApiError ? error.message : 'Failed to revoke session';
        notifications.show({
          title: 'Error',
          message,
          color: 'red',
        });
        await revalidate(clientId);
        throw error;
      }
    },
    [revalidate],
  );

  const client = useCallback(
    async (clientId: string) => {
      try {
        const result = await apiMutate(
          `${apiBasePath}/users/${clientId}/sessions/revoke-all`,
          { method: 'POST' },
          RevokeAllResultSchema,
        );
        const count = result?.revokedCount ?? 0;
        notifications.show({
          title: 'Success',
          message: `Revoked ${count} sessions`,
          color: 'green',
        });
        await revalidate(clientId);
      } catch (error) {
        const message =
          error instanceof ApiError ? error.message : 'Failed to revoke sessions';
        notifications.show({
          title: 'Error',
          message,
          color: 'red',
        });
        await revalidate(clientId);
        throw error;
      }
    },
    [revalidate],
  );

  return { session, client };
}
