import { Badge, Button, Group, Stack, Table, Text } from '@mantine/core';
import dayjs from 'dayjs';

import { CopyableId } from '../../../components/CopyableId';
import type { ClientListSort, ClientListSortColumn, ClientListSortDirection } from '../api';
import type { ClientSummary } from '../schemas';

type ClientTableProps = {
  clients: ClientSummary[];
  nextCursor: string;
  hasPreviousPage: boolean;
  loading: boolean;
  error: Error | undefined;
  sort: ClientListSort | null;
  onRetry: () => void;
  onNext: () => void;
  onPrevious: () => void;
  onSortChange: (sort: ClientListSort) => void;
  onRowActivate: (clientId: string) => void;
};

function formatTimestamp(value: string): string {
  return dayjs(value).format('YYYY-MM-DD HH:mm');
}

function sortIndicator(active: boolean, direction: ClientListSortDirection): string {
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
  sort,
  onRetry,
  onNext,
  onPrevious,
  onSortChange,
  onRowActivate,
}: ClientTableProps) {
  const handleSort = (column: ClientListSortColumn) => {
    if (sort?.sortBy === column) {
      onSortChange({
        sortBy: column,
        sortDir: sort.sortDir === 'asc' ? 'desc' : 'asc',
      });
      return;
    }

    onSortChange({ sortBy: column, sortDir: 'asc' });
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
                Display name
                {sortIndicator(sort?.sortBy === 'displayName', sort?.sortDir ?? 'asc')}
              </Button>
            </Table.Th>
            <Table.Th>Id</Table.Th>
            <Table.Th>
              <Button variant="subtle" size="compact-sm" onClick={() => handleSort('status')}>
                Status{sortIndicator(sort?.sortBy === 'status', sort?.sortDir ?? 'asc')}
              </Button>
            </Table.Th>
            <Table.Th>
              <Button variant="subtle" size="compact-sm" onClick={() => handleSort('createdAt')}>
                Created{sortIndicator(sort?.sortBy === 'createdAt', sort?.sortDir ?? 'asc')}
              </Button>
            </Table.Th>
            <Table.Th>
              <Button variant="subtle" size="compact-sm" onClick={() => handleSort('updatedAt')}>
                Updated{sortIndicator(sort?.sortBy === 'updatedAt', sort?.sortDir ?? 'asc')}
              </Button>
            </Table.Th>
            <Table.Th>Active sessions</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {clients.map((client) => (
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
