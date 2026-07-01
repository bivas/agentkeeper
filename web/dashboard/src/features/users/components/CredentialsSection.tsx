import { Button, Group, Stack, Text } from '@mantine/core';
import { useState } from 'react';

import { OneTimeSecretDialog } from '../../../components/OneTimeSecretDialog';
import { runMutation } from '../../../lib/api/mutate';
import { createCredential } from '../api';

type PendingSecret = {
  kind: 'credential';
  value: string;
};

type CredentialsSectionProps = {
  clientId: string;
  revalidate: () => Promise<unknown>;
};

export function CredentialsSection({ clientId, revalidate }: CredentialsSectionProps) {
  const [pendingSecret, setPendingSecret] = useState<PendingSecret | null>(null);
  const [creating, setCreating] = useState(false);

  const handleCreate = async () => {
    setCreating(true);

    await runMutation({
      action: 'create credential',
      run: () => createCredential(clientId),
      revalidate,
      successMessage: 'Credential created',
      onSuccess: (result) => {
        setPendingSecret({
          kind: 'credential',
          value: result.secret,
        });
      },
    });

    setCreating(false);
  };

  return (
    <Stack gap="md">
      <Group justify="space-between">
        <Text fw={500}>Credentials</Text>
        <Button loading={creating} onClick={() => void handleCreate()}>
          Create credential
        </Button>
      </Group>

      <Text data-testid="credentials-empty-state" c="dimmed">
        No credentials for this client.
      </Text>

      {pendingSecret ? (
        <OneTimeSecretDialog
          opened
          kind={pendingSecret.kind}
          secret={pendingSecret.value}
          onDone={() => setPendingSecret(null)}
        />
      ) : null}
    </Stack>
  );
}
