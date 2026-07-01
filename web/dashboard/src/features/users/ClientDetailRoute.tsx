import { Badge, Button, Group, Stack, Tabs, Text, Title } from '@mantine/core';
import dayjs from 'dayjs';
import { useCallback, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { useSWRConfig } from 'swr';

import { CopyableId } from '../../components/CopyableId';
import { TypedConfirmationDialog } from '../../components/TypedConfirmationDialog';
import { HttpError } from '../../lib/api/errors';
import { runMutation } from '../../lib/api/mutate';
import { deleteClient, revalidateClientsList, useClientDetail } from './api';
import { ApiKeysSection } from './components/ApiKeysSection';
import { CredentialsSection } from './components/CredentialsSection';
import { OverviewSection } from './components/OverviewSection';
import { PathRulesSection } from './components/PathRulesSection';
import { RolesSection } from './components/RolesSection';
import { SessionsSection } from './components/SessionsSection';

function formatTimestamp(value: string): string {
  return dayjs(value).format('YYYY-MM-DD HH:mm');
}

export function ClientDetailRoute() {
  const { clientId } = useParams();
  const navigate = useNavigate();
  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false);
  const { mutate: boundMutate } = useSWRConfig();
  const { data, error, isLoading, mutate } = useClientDetail(clientId);

  const revalidateList = useCallback(
    () => revalidateClientsList(boundMutate),
    [boundMutate],
  );

  const handleDelete = useCallback(async () => {
    if (!clientId) {
      return;
    }

    const outcome = await runMutation({
      action: 'delete client',
      run: () => deleteClient(clientId),
      revalidate: revalidateList,
      successMessage: 'Client deleted',
      onSuccess: () => {
        setDeleteDialogOpen(false);
        void navigate('/users');
      },
    });

    if (!outcome.ok && outcome.error instanceof HttpError && outcome.error.status === 404) {
      await revalidateList();
    }
  }, [clientId, navigate, revalidateList]);

  if (isLoading) {
    return <Text>Loading client…</Text>;
  }

  if (error && !data) {
    return (
      <Stack data-testid="client-detail-error-state" gap="sm">
        <Text c="red">Failed to load client.</Text>
        <Button variant="light" onClick={() => void mutate()}>
          Retry
        </Button>
      </Stack>
    );
  }

  if (!data) {
    return null;
  }

  const { client, roles, pathRules, apiKeys, activeSessionCount, activeSessionCountCapped } = data;

  return (
    <Stack gap="md">
      <Group justify="space-between" align="flex-start" wrap="nowrap">
        <Stack gap="xs">
          <Title order={2}>{client.displayName}</Title>
          <Group gap="md">
            <CopyableId value={client.id} />
            <Badge variant="light">{client.status}</Badge>
          </Group>
          <Group gap="lg">
            <Text size="sm" c="dimmed">
              Created {formatTimestamp(client.createdAt)}
            </Text>
            <Text size="sm" c="dimmed">
              Updated {formatTimestamp(client.updatedAt)}
            </Text>
          </Group>
        </Stack>
        <Button color="red" variant="light" onClick={() => setDeleteDialogOpen(true)}>
          Delete
        </Button>
      </Group>

      <TypedConfirmationDialog
        opened={deleteDialogOpen}
        title="Delete client"
        expected={client.displayName}
        prompt={`Type ${client.displayName} to confirm deletion of this client.`}
        confirmLabel="Delete client"
        onConfirm={handleDelete}
        onClose={() => setDeleteDialogOpen(false)}
      />

      <Tabs defaultValue="overview" keepMounted={false}>
        <Tabs.List>
          <Tabs.Tab value="overview">Overview</Tabs.Tab>
          <Tabs.Tab value="roles">Roles</Tabs.Tab>
          <Tabs.Tab value="path-rules">Path Rules</Tabs.Tab>
          <Tabs.Tab value="api-keys">API Keys</Tabs.Tab>
          <Tabs.Tab value="credentials">Credentials</Tabs.Tab>
          <Tabs.Tab value="sessions">Sessions</Tabs.Tab>
        </Tabs.List>

        <Tabs.Panel value="overview" pt="md">
          <OverviewSection
            metadata={client.metadata ?? {}}
            activeSessionCount={activeSessionCount}
            activeSessionCountCapped={activeSessionCountCapped}
          />
        </Tabs.Panel>

        <Tabs.Panel value="roles" pt="md">
          <RolesSection clientId={client.id} roles={roles} revalidate={mutate} />
        </Tabs.Panel>

        <Tabs.Panel value="path-rules" pt="md">
          <PathRulesSection clientId={client.id} pathRules={pathRules} revalidate={mutate} />
        </Tabs.Panel>

        <Tabs.Panel value="api-keys" pt="md">
          <ApiKeysSection clientId={client.id} apiKeys={apiKeys} revalidate={mutate} />
        </Tabs.Panel>

        <Tabs.Panel value="credentials" pt="md">
          <CredentialsSection clientId={client.id} revalidate={mutate} />
        </Tabs.Panel>

        <Tabs.Panel value="sessions" pt="md">
          <SessionsSection
            clientId={client.id}
            activeSessionCount={activeSessionCount}
            activeSessionCountCapped={activeSessionCountCapped}
            revalidate={mutate}
            detailError={error}
          />
        </Tabs.Panel>
      </Tabs>
    </Stack>
  );
}
