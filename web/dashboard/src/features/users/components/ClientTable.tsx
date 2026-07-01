import { Badge, Button, Group, Stack, Table, Text } from '@mantine/core';
import dayjs from 'dayjs';
import { useMemo, useState } from 'react';

import { CopyableId } from '../../../components/CopyableId';
import type { ClientSummary } from '../schemas';

type SortColumn = 'displayName' | 'status' | 'createdAt' | 'updatedAt';
type SortDirection = 'asc' | 'desc';

type ClientTableProps = {
  clients: ClientSummary[];
  nextCursor: string;
  hasPreviousPage: boolean;
  loading: boolean;
  error: Error | undefined;
  onRetry: () => void;
  onNext: () => void;
  onPrevious: () => void;
  onRowActivate: (clientId: string) => void;
};

function sortClients(
  clients: ClientSummary[],
  column: SortColumn,
  direction: SortDirection,
): ClientSummary[] {
  const sorted = [...clients];

  sorted.sort((left, right) => {
    const leftValue = left[column];
    const rightValue = right[column];

    if (leftValue < rightValue) {
      return direction === 'asc' ? -1 : 1;
    }

    if (leftValue > rightValue) {
      return direction === 'asc' ? 1 : -1;
    }

    return 0;
  });

  return sorted;
}

function formatTimestamp(value: string): string {
  return dayjs(value).format('YYYY-MM-DD HH:mm');
}

function sortIndicator(active: boolean, direction: SortDirection): string {
  if (!active) {
    return '';
  }

  return direction === 'asc' ? ' ↑' : ' ↓';
}

function formatSessionCount(count: number, capped: boolean): string {
  if (capped) {
    return `${count}+`;
  }

  return String(count);
}

export function ClientTable({
  clients,
  nextCursor,
  hasPreviousPage,
  loading,
  error,
  onRetry,
  onNext,
  onPrevious,
  onRowActivate,
}: ClientTableProps) {
  const [sortColumn, setSortColumn] = useState<SortColumn | null>(null);
  const [sortDirection, setSortDirection] = useState<SortDirection>('asc');

  const sortedClients = useMemo(() => {
    if (!sortColumn) {
      return clients;
    }

    return sortClients(clients, sortColumn, sortDirection);
  }, [clients, sortColumn, sortDirection]);

  const handleSort = (column: SortColumn) => {
    if (sortColumn === column) {
      setSortDirection((current) => (current === 'asc' ? 'desc' : 'asc'));
      return;
    }

    setSortColumn(column);
    setSortDirection('asc');
  };

  if (loading) {
    return <Text>Loading clients…</Text>;
  }

  if (error) {
    return (
      <Stack data-testid="clients-error-state" gap="sm">
        <Text c="red">Failed to load clients.</Text>
        <Button variant="light" onClick={onRetry}>
          Retry
        </Button>
      </Stack>
    );
  }

  if (clients.length === 0) {
    return (
      <Text data-testid="clients-empty-state" c="dimmed">
        No clients match your filters.
      </Text>
    );
  }

  return (
    <Stack gap="md">
      <Table highlightOnHover striped>
        <Table.Thead>
          <Table.Tr>
            <Table.Th>
              <Button
                variant="subtle"
                size="compact-sm"
                onClick={() => handleSort('displayName')}
              >
                Display name{sortIndicator(sortColumn === 'displayName', sortDirection)}
              </Button>
            </Table.Th>
            <Table.Th>Id</Table.Th>
            <Table.Th>
              <Button variant="subtle" size="compact-sm" onClick={() => handleSort('status')}>
                Status{sortIndicator(sortColumn === 'status', sortDirection)}
              </Button>
            </Table.Th>
            <Table.Th>
              <Button variant="subtle" size="compact-sm" onClick={() => handleSort('createdAt')}>
                Created{sortIndicator(sortColumn === 'createdAt', sortDirection)}
              </Button>
            </Table.Th>
            <Table.Th>
              <Button variant="subtle" size="compact-sm" onClick={() => handleSort('updatedAt')}>
                Updated{sortIndicator(sortColumn === 'updatedAt', sortDirection)}
              </Button>
            </Table.Th>
            <Table.Th>Active sessions</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {sortedClients.map((client) => (
            <Table.Tr
              key={client.id}
              aria-label={client.displayName}
              style={{ cursor: 'pointer' }}
              onClick={() => onRowActivate(client.id)}
            >
              <Table.Td>{client.displayName}</Table.Td>
              <Table.Td>
                <CopyableId value={client.id} truncate />
              </Table.Td>
              <Table.Td>
                <Badge variant="light">{client.status}</Badge>
              </Table.Td>
              <Table.Td title={client.createdAt}>{formatTimestamp(client.createdAt)}</Table.Td>
              <Table.Td title={client.updatedAt}>{formatTimestamp(client.updatedAt)}</Table.Td>
              <Table.Td data-testid="client-active-session-count">
                {formatSessionCount(client.activeSessionCount, client.activeSessionCountCapped)}
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>

      <Group>
        <Button variant="default" disabled={!hasPreviousPage} onClick={onPrevious}>
          Previous page
        </Button>
        <Button variant="default" disabled={!nextCursor} onClick={onNext}>
          Next page
        </Button>
      </Group>
    </Stack>
  );
}
