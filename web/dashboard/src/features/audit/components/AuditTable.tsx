import { useState, type MouseEvent } from 'react';
import { ActionIcon, Badge, Button, Table, Text, Tooltip } from '@mantine/core';
import { useClipboard } from '@mantine/hooks';
import { notifications } from '@mantine/notifications';
import { IconCopy } from '@tabler/icons-react';
import dayjs from 'dayjs';
import relativeTime from 'dayjs/plugin/relativeTime';

import type { AuditEvent } from '../schemas';
import { AuditEventDrawer } from './AuditEventDrawer';
import { Empty, Error, Loading } from './states';

dayjs.extend(relativeTime);

function formatTarget(target: AuditEvent['target']): string {
  if (!target) {
    return '—';
  }
  if (target.name) {
    return target.name;
  }
  if (target.id) {
    return target.id;
  }
  if (target.type) {
    return target.type;
  }
  return '—';
}

function formatActorName(actor: AuditEvent['actor']): string {
  // `actor.name` is omitted for system/client actors (e.g. MCP secret-broker
  // events) — fall back to the id so the table never renders blank/undefined.
  return actor.name ?? actor.id;
}

function truncateCorrelationId(correlationId: string): string {
  if (correlationId.length <= 12) {
    return correlationId;
  }
  return `${correlationId.slice(0, 8)}…`;
}

function resultColor(status: string): string {
  if (status === 'success') {
    return 'green';
  }
  if (status === 'denied' || status === 'error') {
    return 'red';
  }
  return 'gray';
}

function CorrelationIdCell({ correlationId }: { correlationId: string }) {
  const clipboard = useClipboard({ timeout: 1500 });

  const handleCopy = async (event: MouseEvent) => {
    event.stopPropagation();
    try {
      await clipboard.copy(correlationId);
      notifications.show({
        title: 'Copied',
        message: 'Correlation ID copied to clipboard',
        color: 'green',
      });
    } catch {
      notifications.show({
        title: 'Copy failed',
        message: 'Unable to copy correlation ID to clipboard',
        color: 'red',
      });
    }
  };

  return (
    <div className="flex items-center gap-1">
      <Text size="sm" ff="monospace">
        {truncateCorrelationId(correlationId)}
      </Text>
      <Tooltip label={clipboard.copied ? 'Copied' : 'Copy correlation ID'}>
        <ActionIcon
          variant="subtle"
          size="sm"
          aria-label="Copy correlation ID"
          onClick={(event) => {
            void handleCopy(event);
          }}
        >
          <IconCopy size={14} />
        </ActionIcon>
      </Tooltip>
    </div>
  );
}

export function AuditTable({
  items,
  isLoading,
  error,
  hasMore,
  onLoadMore,
  onGroupByCorrelation,
  livePrependedItems = [],
  liveTailError,
  onRetry,
  onLiveTailRetry,
}: {
  items: AuditEvent[];
  isLoading: boolean;
  error?: Error;
  hasMore: boolean;
  onLoadMore(): void;
  onGroupByCorrelation?(correlationId: string): void;
  livePrependedItems?: AuditEvent[];
  liveTailError?: Error;
  onRetry(): void;
  onLiveTailRetry?(): void;
}) {
  const [selectedEvent, setSelectedEvent] = useState<AuditEvent | null>(null);
  const displayedItems = [...livePrependedItems, ...items];

  const handleGroupByCorrelation = (correlationId: string) => {
    setSelectedEvent(null);
    onGroupByCorrelation?.(correlationId);
  };

  if (error && displayedItems.length === 0) {
    return <Error message={error.message || 'Failed to load audit events'} onRetry={onRetry} />;
  }

  if (isLoading && displayedItems.length === 0) {
    return <Loading />;
  }

  if (!isLoading && displayedItems.length === 0) {
    return <Empty />;
  }

  return (
    <div className="flex flex-col gap-4">
      {liveTailError ? (
        <Error
          message={liveTailError.message || 'Live tail poll failed'}
          onRetry={() => {
            onLiveTailRetry?.();
          }}
        />
      ) : null}
      <Table highlightOnHover striped>
        <Table.Thead>
          <Table.Tr>
            <Table.Th>Timestamp</Table.Th>
            <Table.Th>Actor</Table.Th>
            <Table.Th>Action</Table.Th>
            <Table.Th>Target</Table.Th>
            <Table.Th>Result</Table.Th>
            <Table.Th>Correlation ID</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {displayedItems.map((event) => {
            const absolute = dayjs(event.timestamp).format('YYYY-MM-DD HH:mm:ss');
            const relative = dayjs(event.timestamp).fromNow();

            return (
              <Table.Tr
                key={event.id}
                onClick={() => setSelectedEvent(event)}
                style={{ cursor: 'pointer' }}
                aria-label={`${event.action} ${formatActorName(event.actor)}`}
              >
                <Table.Td>
                  <Tooltip label={relative}>
                    <Text size="sm">{absolute}</Text>
                  </Tooltip>
                </Table.Td>
                <Table.Td>
                  <Text size="sm">{event.actor.type}</Text>
                  <Text size="sm" fw={500}>
                    {formatActorName(event.actor)}
                  </Text>
                </Table.Td>
                <Table.Td>
                  <Text size="sm">{event.action}</Text>
                </Table.Td>
                <Table.Td>
                  <Text size="sm">{formatTarget(event.target)}</Text>
                </Table.Td>
                <Table.Td>
                  <Badge color={resultColor(event.result.status)} variant="light">
                    {event.result.status}
                  </Badge>
                </Table.Td>
                <Table.Td>
                  {event.correlationId ? (
                    <CorrelationIdCell correlationId={event.correlationId} />
                  ) : (
                    <Text size="sm" c="dimmed">
                      —
                    </Text>
                  )}
                </Table.Td>
              </Table.Tr>
            );
          })}
        </Table.Tbody>
      </Table>
      {hasMore ? (
        <Button variant="light" onClick={onLoadMore}>
          Load more
        </Button>
      ) : null}
      <AuditEventDrawer
        event={selectedEvent}
        onClose={() => setSelectedEvent(null)}
        onGroupByCorrelation={handleGroupByCorrelation}
      />
    </div>
  );
}
