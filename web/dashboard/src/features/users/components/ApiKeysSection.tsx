import { Button, Group, Stack, Table, Text } from '@mantine/core';
import dayjs from 'dayjs';
import { useState } from 'react';

import { ConfirmDialog } from '../../../components/ConfirmDialog';
import { OneTimeSecretDialog } from '../../../components/OneTimeSecretDialog';
import { runMutation } from '../../../lib/api/mutate';
import { createApiKey, revokeApiKey } from '../api';
import type { ApiKeySummary } from '../schemas';

type PendingSecret = {
  kind: 'apiKey';
  value: string;
  meta?: { keyPrefix?: string; expiresAt?: string | null };
};

type ApiKeysSectionProps = {
  clientId: string;
  apiKeys: ApiKeySummary[];
  revalidate: () => Promise<unknown>;
};

function formatTimestamp(value: string): string {
  return dayjs(value).format('YYYY-MM-DD HH:mm');
}

export function ApiKeysSection({ clientId, apiKeys, revalidate }: ApiKeysSectionProps) {
  const [pendingSecret, setPendingSecret] = useState<PendingSecret | null>(null);
  const [revokeTarget, setRevokeTarget] = useState<ApiKeySummary | null>(null);
  const [creating, setCreating] = useState(false);

  const handleCreate = async () => {
    setCreating(true);

    await runMutation({
      action: 'create API key',
      run: () => createApiKey(clientId),
      revalidate,
      successMessage: 'API key created',
      onSuccess: (result) => {
        setPendingSecret({
          kind: 'apiKey',
          value: result.key,
          meta: {
            keyPrefix: result.keyPrefix,
            expiresAt: result.expiresAt ?? null,
          },
        });
      },
    });

    setCreating(false);
  };

  const handleRevoke = async () => {
    if (!revokeTarget) {
      return;
    }

    const keyId = revokeTarget.id;

    const outcome = await runMutation({
      action: 'revoke API key',
      run: () => revokeApiKey(clientId, keyId),
      revalidate,
      successMessage: 'API key revoked',
      onSuccess: () => {
        setRevokeTarget(null);
      },
    });

    if (!outcome.ok) {
      setRevokeTarget(null);
      await revalidate();
    }
  };

  return (
    <Stack gap="md">
      <Group justify="space-between">
        <Text fw={500}>API Keys</Text>
        <Button loading={creating} onClick={() => void handleCreate()}>
          Create API key
        </Button>
      </Group>

      {apiKeys.length === 0 ? (
        <Text data-testid="api-keys-empty-state" c="dimmed">
          No API keys for this client.
        </Text>
      ) : (
        <Table>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>ID</Table.Th>
              <Table.Th>Prefix</Table.Th>
              <Table.Th>Status</Table.Th>
              <Table.Th>Created</Table.Th>
              <Table.Th>Expires</Table.Th>
              <Table.Th />
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {apiKeys.map((apiKey) => (
              <Table.Tr key={apiKey.id}>
                <Table.Td>{apiKey.id}</Table.Td>
                <Table.Td>{apiKey.keyPrefix}</Table.Td>
                <Table.Td>{apiKey.status}</Table.Td>
                <Table.Td>{formatTimestamp(apiKey.createdAt)}</Table.Td>
                <Table.Td>
                  {apiKey.expiresAt ? formatTimestamp(apiKey.expiresAt) : '—'}
                </Table.Td>
                <Table.Td>
                  <Button
                    variant="light"
                    color="red"
                    size="xs"
                    onClick={() => setRevokeTarget(apiKey)}
                  >
                    Revoke
                  </Button>
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      )}

      {pendingSecret ? (
        <OneTimeSecretDialog
          opened
          kind={pendingSecret.kind}
          secret={pendingSecret.value}
          meta={pendingSecret.meta}
          onDone={() => setPendingSecret(null)}
        />
      ) : null}

      <ConfirmDialog
        opened={revokeTarget !== null}
        title="Revoke API key"
        message="This API key will stop working immediately. This cannot be undone."
        confirmLabel="Revoke"
        onConfirm={handleRevoke}
        onClose={() => setRevokeTarget(null)}
      />
    </Stack>
  );
}
