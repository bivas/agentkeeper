import { ActionIcon, Badge, Button, Stack, Table, Text, Tooltip } from '@mantine/core';
import { useClipboard, useInterval } from '@mantine/hooks';
import { IconCheck, IconCopy } from '@tabler/icons-react';
import { useState } from 'react';

import type { SessionItem, SessionStatus } from '../api/schemas';
import type { FilterState } from '../filters';
import { RevokeSessionModal } from './RevokeSessionModal';
import {
  expiryCountdown,
  formatAbsolute,
  formatRelative,
  LIVE_TICK_MS,
} from '../lib/time';

type SessionRowProps = {
  session: SessionItem;
  filters: FilterState;
  onSessionClick?: (session: SessionItem) => void;
};

function truncateSessionId(sessionId: string): string {
  if (sessionId.length <= 8) {
    return sessionId;
  }

  return `${sessionId.slice(0, 8)}…`;
}

function statusColor(status: SessionStatus): string {
  switch (status) {
    case 'active':
      return 'green';
    case 'expired':
      return 'gray';
    case 'revoked':
      return 'red';
  }
}

function TimestampCell({ iso, nowMs }: { iso: string; nowMs: number }) {
  return (
    <Stack gap={0}>
      <Text size="sm">{formatAbsolute(iso)}</Text>
      <Text size="xs" c="dimmed">
        {formatRelative(iso, nowMs)}
      </Text>
    </Stack>
  );
}

function ExpiresCell({ expiresAt, nowMs }: { expiresAt: string; nowMs: number }) {
  return (
    <Stack gap={0}>
      <Text size="sm">{formatAbsolute(expiresAt)}</Text>
      <Text size="xs" c="dimmed">
        {expiryCountdown(expiresAt, nowMs)}
      </Text>
    </Stack>
  );
}

export function SessionRow({ session, filters, onSessionClick }: SessionRowProps) {
  const [nowMs, setNowMs] = useState(() => Date.now());
  const [revokeOpen, setRevokeOpen] = useState(false);
  const { copied, copy } = useClipboard();
  useInterval(() => setNowMs(Date.now()), LIVE_TICK_MS);

  const apiKeyPrefix = session.apiKeyPrefix ?? '';

  return (
    <>
      <Table.Tr
        aria-label={truncateSessionId(session.sessionId)}
        style={onSessionClick ? { cursor: 'pointer' } : undefined}
        onClick={() => onSessionClick?.(session)}
      >
      <Table.Td>
        <Stack gap={4} align="flex-start">
          <Text size="sm" ff="monospace">
            {truncateSessionId(session.sessionId)}
          </Text>
          <Tooltip label={copied ? 'Copied' : 'Copy session id'} withArrow>
            <ActionIcon
              variant="subtle"
              size="sm"
              color={copied ? 'teal' : 'gray'}
              aria-label="Copy session id"
              onClick={(event) => {
                event.stopPropagation();
                copy(session.sessionId);
              }}
            >
              {copied ? <IconCheck size={14} /> : <IconCopy size={14} />}
            </ActionIcon>
          </Tooltip>
        </Stack>
      </Table.Td>
      <Table.Td>
        <Badge
          color={statusColor(session.status)}
          variant="light"
          data-testid="session-status-badge"
        >
          {session.status}
        </Badge>
      </Table.Td>
      <Table.Td>
        <TimestampCell iso={session.createdAt} nowMs={nowMs} />
      </Table.Td>
      <Table.Td>
        <ExpiresCell expiresAt={session.expiresAt} nowMs={nowMs} />
      </Table.Td>
      <Table.Td>
        <TimestampCell iso={session.lastActivityAt} nowMs={nowMs} />
      </Table.Td>
      <Table.Td>
        <Text size="sm" data-testid="session-api-key-prefix">
          {apiKeyPrefix}
        </Text>
      </Table.Td>
      <Table.Td>
        <Button
          variant="subtle"
          color="red"
          size="xs"
          aria-label={`Revoke session ${truncateSessionId(session.sessionId)}`}
          onClick={(event) => {
            event.stopPropagation();
            setRevokeOpen(true);
          }}
        >
          Revoke
        </Button>
      </Table.Td>
    </Table.Tr>
    <RevokeSessionModal
      opened={revokeOpen}
      onClose={() => setRevokeOpen(false)}
      sessionId={session.sessionId}
      clientId={session.clientId}
      filters={filters}
    />
    </>
  );
}
