import { ActionIcon, Button, Drawer, Group, Stack, Text, Tooltip } from '@mantine/core';
import { useClipboard } from '@mantine/hooks';
import { notifications } from '@mantine/notifications';
import { IconCopy } from '@tabler/icons-react';

import type { AuditEvent } from '../schemas';

function formatValue(value: unknown): string {
  if (value === undefined || value === null || value === '') {
    return '—';
  }
  if (Array.isArray(value)) {
    return value.join(', ');
  }
  if (typeof value === 'object') {
    return JSON.stringify(value);
  }
  return String(value);
}

function flattenAuditEvent(event: AuditEvent): Array<{ key: string; value: string }> {
  const entries: Array<{ key: string; value: string }> = [
    { key: 'id', value: event.id },
    { key: 'timestamp', value: event.timestamp },
    { key: 'schemaVersion', value: event.schemaVersion },
    { key: 'action', value: event.action },
    { key: 'correlationId', value: formatValue(event.correlationId) },
    { key: 'actor.id', value: event.actor.id },
    { key: 'actor.type', value: event.actor.type },
    { key: 'actor.name', value: formatValue(event.actor.name) },
    { key: 'actor.roles', value: formatValue(event.actor.roles) },
    { key: 'target.id', value: formatValue(event.target?.id) },
    { key: 'target.type', value: formatValue(event.target?.type) },
    { key: 'target.name', value: formatValue(event.target?.name) },
    { key: 'result.status', value: event.result.status },
    { key: 'result.reason', value: formatValue(event.result.reason) },
    { key: 'source.service', value: event.source.service },
    { key: 'source.instance', value: formatValue(event.source.instance) },
  ];

  if (event.metadata) {
    for (const [metadataKey, metadataValue] of Object.entries(event.metadata)) {
      entries.push({
        key: `metadata.${metadataKey}`,
        value: formatValue(metadataValue),
      });
    }
  }

  return entries;
}

function CorrelationIdCopy({ correlationId }: { correlationId: string }) {
  const clipboard = useClipboard({ timeout: 1500 });

  const handleCopy = async () => {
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
    <Tooltip label={clipboard.copied ? 'Copied' : 'Copy correlation ID'}>
      <ActionIcon
        variant="subtle"
        size="sm"
        aria-label="Copy correlation ID"
        onClick={() => {
          void handleCopy();
        }}
      >
        <IconCopy size={14} />
      </ActionIcon>
    </Tooltip>
  );
}

export function AuditEventDrawer({
  event,
  onClose,
  onGroupByCorrelation,
}: {
  event: AuditEvent | null;
  onClose(): void;
  onGroupByCorrelation(correlationId: string): void;
}) {
  const clipboard = useClipboard({ timeout: 1500 });

  const handleCopyJson = async () => {
    if (!event) {
      return;
    }

    try {
      await clipboard.copy(JSON.stringify(event, null, 2));
      notifications.show({
        title: 'Copied',
        message: 'Event JSON copied to clipboard',
        color: 'green',
      });
    } catch {
      notifications.show({
        title: 'Copy failed',
        message: 'Unable to copy event JSON to clipboard',
        color: 'red',
      });
    }
  };

  const entries = event ? flattenAuditEvent(event) : [];

  return (
    <Drawer
      opened={event !== null}
      onClose={onClose}
      position="right"
      title="Audit Event"
      closeOnClickOutside
      closeOnEscape
    >
      {event ? (
        <Stack gap="md">
          <Group>
            <Button variant="light" onClick={() => void handleCopyJson()}>
              Copy JSON
            </Button>
            {event.correlationId ? (
              <Button
                variant="light"
                onClick={() => {
                  onGroupByCorrelation(event.correlationId!);
                  onClose();
                }}
              >
                Group by correlation ID
              </Button>
            ) : null}
          </Group>
          <Stack gap="xs">
            {entries.map(({ key, value }) => (
              <Group key={key} align="flex-start" wrap="nowrap" gap="sm">
                <Text size="sm" fw={500} miw={160}>
                  {key}
                </Text>
                <Text size="sm" style={{ wordBreak: 'break-word' }}>
                  {value}
                </Text>
                {key === 'correlationId' && event.correlationId ? (
                  <CorrelationIdCopy correlationId={event.correlationId} />
                ) : null}
              </Group>
            ))}
          </Stack>
        </Stack>
      ) : null}
    </Drawer>
  );
}
