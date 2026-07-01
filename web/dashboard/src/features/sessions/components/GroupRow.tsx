import { ActionIcon, Button, Stack, Table, Text } from '@mantine/core';
import { IconChevronDown, IconChevronRight } from '@tabler/icons-react';
import { useState } from 'react';

import type { ClientSessionGroup, SessionItem } from '../api/schemas';
import type { FilterState } from '../filters';
import { formatAbsolute, formatRelative } from '../lib/time';
import { ClientSessionList } from './ClientSessionList';
import { RevokeAllModal } from './RevokeAllModal';

type GroupRowProps = {
  group: ClientSessionGroup;
  filters: FilterState;
  refreshIntervalMs: number;
  isExpanded: boolean;
  onToggleExpand: () => void;
  onSessionClick?: (session: SessionItem) => void;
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

export function GroupRow({
  group,
  filters,
  refreshIntervalMs,
  isExpanded,
  onToggleExpand,
  onSessionClick,
}: GroupRowProps) {
  const [revokeAllOpen, setRevokeAllOpen] = useState(false);
  const showRotation = group.sessionCount > 1;
  const expandLabel = isExpanded ? `Collapse ${group.clientName}` : `Expand ${group.clientName}`;

  return (
    <>
      <Table.Tr aria-label={group.clientName}>
        <Table.Td>
          <Stack gap={4} align="flex-start">
            <ActionIcon
              variant="subtle"
              size="sm"
              aria-label={expandLabel}
              aria-expanded={isExpanded}
              onClick={onToggleExpand}
            >
              {isExpanded ? <IconChevronDown size={16} /> : <IconChevronRight size={16} />}
            </ActionIcon>
            <Stack gap={0}>
              <Text size="sm" fw={500}>
                {group.clientName}
              </Text>
              <Text size="xs" c="dimmed">
                {group.clientId}
              </Text>
            </Stack>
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
        <Table.Td>
          <Button
            variant="subtle"
            color="red"
            size="xs"
            aria-label={`Revoke all sessions for ${group.clientName}`}
            onClick={() => setRevokeAllOpen(true)}
          >
            Revoke all
          </Button>
        </Table.Td>
      </Table.Tr>
      {isExpanded ? (
        <ClientSessionList
          clientId={group.clientId}
          filters={filters}
          refreshIntervalMs={refreshIntervalMs}
          onSessionClick={onSessionClick}
        />
      ) : null}
      <RevokeAllModal
        opened={revokeAllOpen}
        onClose={() => setRevokeAllOpen(false)}
        clientId={group.clientId}
        clientName={group.clientName}
        filters={filters}
      />
    </>
  );
}
