import { Table } from '@mantine/core';

import type { SessionItem } from '../api/schemas';
import type { FilterState } from '../filters';
import { useClientSessions } from '../api/useClientSessions';
import { SessionRow } from './SessionRow';
import { EmptyState } from './states/EmptyState';
import { ErrorState } from './states/ErrorState';
import { LoadingState } from './states/LoadingState';

type ClientSessionListProps = {
  clientId: string;
  filters: FilterState;
  refreshIntervalMs: number;
  onSessionClick?: (session: SessionItem) => void;
};

export function ClientSessionList({
  clientId,
  filters,
  refreshIntervalMs,
  onSessionClick,
}: ClientSessionListProps) {
  const { data, error, isLoading, mutate } = useClientSessions(
    clientId,
    filters,
    refreshIntervalMs,
  );

  if (isLoading) {
    return (
      <Table.Tr>
        <Table.Td colSpan={7}>
          <LoadingState />
        </Table.Td>
      </Table.Tr>
    );
  }

  if (error) {
    return (
      <Table.Tr>
        <Table.Td colSpan={7}>
          <ErrorState onRetry={() => void mutate()} />
        </Table.Td>
      </Table.Tr>
    );
  }

  if (!data || data.sessions.length === 0) {
    return (
      <Table.Tr>
        <Table.Td colSpan={7}>
          <EmptyState />
        </Table.Td>
      </Table.Tr>
    );
  }

  return (
    <>
      {data.sessions.map((session) => (
        <SessionRow
          key={session.sessionId}
          session={session}
          filters={filters}
          onSessionClick={onSessionClick}
        />
      ))}
    </>
  );
}
