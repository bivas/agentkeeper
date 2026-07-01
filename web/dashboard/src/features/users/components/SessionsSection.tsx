import { Button, Group, Stack, Text } from '@mantine/core';
import { useState } from 'react';

import { TypedConfirmationDialog } from '../../../components/TypedConfirmationDialog';
import { runMutation } from '../../../lib/api/mutate';
import { revokeAllSessions } from '../api';

const REVOKE_ALL_CONFIRMATION_WORD = 'REVOKE';

type SessionsSectionProps = {
  clientId: string;
  activeSessionCount: number;
  activeSessionCountCapped: boolean;
  revalidate: () => Promise<unknown>;
  detailError?: unknown;
};

function formatSessionCount(count: number, capped: boolean): string {
  if (capped) {
    return `${count}+`;
  }

  return String(count);
}

export function SessionsSection({
  clientId,
  activeSessionCount,
  activeSessionCountCapped,
  revalidate,
  detailError,
}: SessionsSectionProps) {
  const [revokeDialogOpen, setRevokeDialogOpen] = useState(false);

  const handleRevokeAll = async () => {
    await runMutation({
      action: 'revoke all sessions',
      run: () => revokeAllSessions(clientId),
      revalidate,
      successMessage: (result) =>
        `Revoked ${result.revokedCount} session${result.revokedCount === 1 ? '' : 's'}`,
      onSuccess: () => {
        setRevokeDialogOpen(false);
      },
    });
  };

  if (detailError) {
    return (
      <Stack data-testid="sessions-error-state" gap="sm">
        <Text c="red">Failed to load session data.</Text>
        <Button variant="light" onClick={() => void revalidate()}>
          Retry
        </Button>
      </Stack>
    );
  }

  return (
    <Stack gap="md">
      {activeSessionCount === 0 ? (
        <Text data-testid="sessions-empty-state" c="dimmed">
          No active sessions.
        </Text>
      ) : (
        <div>
          <Text fw={500} mb="xs">
            Active sessions
          </Text>
          <Text data-testid="sessions-active-count">
            {formatSessionCount(activeSessionCount, activeSessionCountCapped)}
          </Text>
        </div>
      )}

      <Group>
        <Button
          color="red"
          variant="light"
          disabled={activeSessionCount === 0}
          onClick={() => setRevokeDialogOpen(true)}
        >
          Revoke All
        </Button>
      </Group>

      <TypedConfirmationDialog
        opened={revokeDialogOpen}
        title="Revoke all sessions"
        expected={REVOKE_ALL_CONFIRMATION_WORD}
        prompt={`Type ${REVOKE_ALL_CONFIRMATION_WORD} to confirm revoking all active sessions for this client.`}
        confirmLabel="Revoke All"
        onConfirm={handleRevokeAll}
        onClose={() => setRevokeDialogOpen(false)}
      />
    </Stack>
  );
}
