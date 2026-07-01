import { Text } from '@mantine/core';

export function EmptyState() {
  return (
    <Text c="dimmed" data-testid="sessions-empty">
      No active sessions
    </Text>
  );
}
