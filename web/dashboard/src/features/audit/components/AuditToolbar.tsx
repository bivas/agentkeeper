import { Group, Text } from '@mantine/core';

export function AuditToolbar({
  loadedCount,
  hasMore,
  elapsedMs,
}: {
  loadedCount: number;
  hasMore: boolean;
  elapsedMs: number;
}) {
  const eventLabel = loadedCount === 1 ? 'event' : 'events';

  return (
    <Group gap="md">
      <Text size="sm">
        {loadedCount} {eventLabel}
        {hasMore ? ' (more available)' : ''}
      </Text>
      <Text size="sm" c="dimmed">
        {elapsedMs} ms
      </Text>
    </Group>
  );
}
