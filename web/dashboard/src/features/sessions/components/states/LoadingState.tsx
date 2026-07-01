import { Skeleton, Stack } from '@mantine/core';

export function LoadingState() {
  return (
    <Stack gap="sm" data-testid="sessions-loading">
      <Skeleton height={36} radius="sm" />
      <Skeleton height={36} radius="sm" />
      <Skeleton height={36} radius="sm" />
    </Stack>
  );
}
