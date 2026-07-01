import { Table } from '@mantine/core';
import { useCallback, useState } from 'react';

import type { SessionItem } from '../api/schemas';
import type { FilterState } from '../filters';
import { useSessionGroups } from '../api/useSessionGroups';
import { GroupRow } from './GroupRow';
import { EmptyState } from './states/EmptyState';
import { ErrorState } from './states/ErrorState';
import { LoadingState } from './states/LoadingState';

type GroupTableProps = {
  filters: FilterState;
  refreshIntervalMs: number;
  onSessionClick?: (session: SessionItem) => void;
};

export function GroupTable({ filters, refreshIntervalMs, onSessionClick }: GroupTableProps) {
  const { data, error, isLoading, mutate } = useSessionGroups(filters, refreshIntervalMs);
  const [expandedClientIds, setExpandedClientIds] = useState<Set<string>>(() => new Set());

  const toggleExpand = useCallback((clientId: string) => {
    setExpandedClientIds((prev) => {
      const next = new Set(prev);
      if (next.has(clientId)) {
        next.delete(clientId);
      } else {
        next.add(clientId);
      }
      return next;
    });
  }, []);

  if (isLoading) {
    return <LoadingState />;
  }

  if (error) {
    return <ErrorState onRetry={() => void mutate()} />;
  }

  if (!data || data.groups.length === 0) {
    return <EmptyState />;
  }

  return (
    <Table striped highlightOnHover>
      <Table.Thead>
        <Table.Tr>
          <Table.Th>Client</Table.Th>
          <Table.Th>Sessions</Table.Th>
          <Table.Th>Earliest Created</Table.Th>
          <Table.Th>Latest Expires</Table.Th>
          <Table.Th>Latest Activity</Table.Th>
          <Table.Th>Latest Rotation</Table.Th>
          <Table.Th>Actions</Table.Th>
        </Table.Tr>
      </Table.Thead>
      <Table.Tbody>
        {data.groups.map((group) => (
          <GroupRow
            key={group.clientId}
            group={group}
            filters={filters}
            refreshIntervalMs={refreshIntervalMs}
            isExpanded={expandedClientIds.has(group.clientId)}
            onToggleExpand={() => toggleExpand(group.clientId)}
            onSessionClick={onSessionClick}
          />
        ))}
      </Table.Tbody>
    </Table>
  );
}
