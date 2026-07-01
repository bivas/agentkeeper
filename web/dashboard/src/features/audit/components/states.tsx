import { Alert, Button, Center, Loader, Stack, Text } from '@mantine/core';

export function Loading({ label = 'Loading events…' }: { label?: string }) {
  return (
    <Center py="xl">
      <Stack align="center" gap="sm">
        <Loader />
        <Text size="sm" c="dimmed">
          {label}
        </Text>
      </Stack>
    </Center>
  );
}

export function Empty({ message = 'No events found' }: { message?: string }) {
  return (
    <Center py="xl">
      <Text c="dimmed">{message}</Text>
    </Center>
  );
}

export function Error({
  message,
  onRetry,
}: {
  message: string;
  onRetry(): void;
}) {
  return (
    <Alert color="red" title="Failed to load events">
      <Stack gap="sm">
        <Text size="sm">{message}</Text>
        <Button variant="light" color="red" onClick={onRetry}>
          Retry
        </Button>
      </Stack>
    </Alert>
  );
}
