import {
  Badge,
  Button,
  Drawer,
  Group,
  Stack,
  Text,
  Title,
} from '@mantine/core';
import { useClipboard, useInterval } from '@mantine/hooks';
import { IconCheck, IconCopy } from '@tabler/icons-react';
import { useState, type ReactNode } from 'react';
import { useNavigate } from 'react-router-dom';

import type { SessionItem, SessionStatus } from '../api/schemas';
import type { FilterState } from '../filters';
import {
  expiryCountdown,
  formatAbsolute,
  formatRelative,
  LIVE_TICK_MS,
} from '../lib/time';
import { RevokeSessionModal } from './RevokeSessionModal';

type SessionDrawerProps = {
  opened: boolean;
  onClose: () => void;
  session: SessionItem | null;
  filters: FilterState;
};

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

function DetailField({ label, children }: { label: string; children: ReactNode }) {
  return (
    <Stack gap={4}>
      <Text size="xs" c="dimmed" tt="uppercase" fw={500}>
        {label}
      </Text>
      {children}
    </Stack>
  );
}

function TimestampValue({ iso, nowMs }: { iso: string; nowMs: number }) {
  return (
    <Stack gap={0}>
      <Text size="sm">{formatAbsolute(iso)}</Text>
      <Text size="xs" c="dimmed">
        {formatRelative(iso, nowMs)}
      </Text>
    </Stack>
  );
}

export function SessionDrawer({ opened, onClose, session, filters }: SessionDrawerProps) {
  const navigate = useNavigate();
  const [nowMs, setNowMs] = useState(() => Date.now());
  const [revokeOpen, setRevokeOpen] = useState(false);
  const { copied, copy } = useClipboard();
  useInterval(() => setNowMs(Date.now()), LIVE_TICK_MS);

  if (!session) {
    return null;
  }

  const apiKeyPrefix = session.apiKeyPrefix ?? '';
  const truncatedId =
    session.sessionId.length <= 8
      ? session.sessionId
      : `${session.sessionId.slice(0, 8)}…`;

  const handleViewAuditEvents = () => {
    const params = new URLSearchParams({
      target_id: session.sessionId,
      target_type: 'session',
    });
    navigate(`/audit?${params.toString()}`);
  };

  return (
    <>
      <Drawer
        opened={opened}
        onClose={onClose}
        title={<Title order={4}>Session detail</Title>}
        position="right"
        size="md"
      >
        <Stack gap="md">
          <DetailField label="Session ID">
            <Group gap="xs">
              <Text size="sm" ff="monospace">
                {session.sessionId}
              </Text>
              <Button
                variant="subtle"
                size="compact-xs"
                leftSection={copied ? <IconCheck size={14} /> : <IconCopy size={14} />}
                aria-label="Copy session id"
                onClick={() => copy(session.sessionId)}
              >
                {copied ? 'Copied' : 'Copy'}
              </Button>
            </Group>
          </DetailField>

          <DetailField label="Client ID">
            <Text size="sm" ff="monospace">
              {session.clientId}
            </Text>
          </DetailField>

          <DetailField label="Status">
            <Badge color={statusColor(session.status)} variant="light">
              {session.status}
            </Badge>
          </DetailField>

          <DetailField label="Created">
            <TimestampValue iso={session.createdAt} nowMs={nowMs} />
          </DetailField>

          <DetailField label="Expires">
            <Stack gap={0}>
              <Text size="sm">{formatAbsolute(session.expiresAt)}</Text>
              <Text size="xs" c="dimmed">
                {expiryCountdown(session.expiresAt, nowMs)}
              </Text>
            </Stack>
          </DetailField>

          <DetailField label="Last activity">
            <TimestampValue iso={session.lastActivityAt} nowMs={nowMs} />
          </DetailField>

          <DetailField label="API key prefix">
            <Text size="sm">{apiKeyPrefix}</Text>
          </DetailField>

          {session.revokedAt ? (
            <DetailField label="Revoked at">
              <TimestampValue iso={session.revokedAt} nowMs={nowMs} />
            </DetailField>
          ) : null}

          <Group mt="md">
            <Button
              variant="light"
              color="blue"
              onClick={handleViewAuditEvents}
            >
              View audit events
            </Button>
            <Button
              variant="light"
              color="red"
              aria-label={`Revoke session ${truncatedId}`}
              onClick={() => setRevokeOpen(true)}
            >
              Revoke
            </Button>
          </Group>
        </Stack>
      </Drawer>

      <RevokeSessionModal
        opened={revokeOpen}
        onClose={() => setRevokeOpen(false)}
        sessionId={session.sessionId}
        clientId={session.clientId}
        filters={filters}
        onRevoked={onClose}
      />
    </>
  );
}
