import { Stack, Table, Text } from '@mantine/core';

import type { ClientSessionGroup } from '../api/schemas';
import { formatAbsolute, formatRelative } from '../lib/time';

type GroupRowProps = {
  group: ClientSessionGroup;
};

function TimestampCell({ iso }: { iso: string }) {
  return (
    <Stack gap={0}>
      <Text size="sm">{formatAbsolute(iso)}</Text>
      <Text size="xs" c="dimmed">
        {formatRelative(iso)}
      </Text>
    </Stack>
  );
}

export function GroupRow({ group }: GroupRowProps) {
  const showRotation = group.sessionCount > 1;

  return (
    <Table.Tr aria-label={group.clientName}>
      <Table.Td>
        <Stack gap={0}>
          <Text size="sm" fw={500}>
            {group.clientName}
          </Text>
          <Text size="xs" c="dimmed">
            {group.clientId}
          </Text>
        </Stack>
      </Table.Td>
      <Table.Td>
        <Text size="sm">{group.sessionCount}</Text>
      </Table.Td>
      <Table.Td>
        <TimestampCell iso={group.earliestCreatedAt} />
      </Table.Td>
      <Table.Td>
        <TimestampCell iso={group.latestExpiresAt} />
      </Table.Td>
      <Table.Td>
        <TimestampCell iso={group.latestActivityAt} />
      </Table.Td>
      <Table.Td>
        {showRotation ? <TimestampCell iso={group.latestRotationAt} /> : null}
      </Table.Td>
    </Table.Tr>
  );
}
