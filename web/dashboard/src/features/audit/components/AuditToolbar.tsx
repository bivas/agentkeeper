import { Group, Switch, Text } from '@mantine/core';

export function AuditToolbar({
  loadedCount,
  hasMore,
  elapsedMs,
  liveTailEnabled,
  onLiveTailChange,
}: {
  loadedCount: number;
  hasMore: boolean;
  elapsedMs: number;
  liveTailEnabled?: boolean;
  onLiveTailChange?(enabled: boolean): void;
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
      {onLiveTailChange ? (
        <Switch
          label="Live tail"
          checked={liveTailEnabled ?? false}
          onChange={(event) => {
            onLiveTailChange(event.currentTarget.checked);
          }}
        />
      ) : null}
    </Group>
  );
}
