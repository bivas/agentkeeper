import { Badge, Button, Group, Stack, Tabs, Text, Title } from '@mantine/core';
import dayjs from 'dayjs';
import { useParams } from 'react-router-dom';

import { CopyableId } from '../../components/CopyableId';
import { useClientDetail } from './api';
import { OverviewSection } from './components/OverviewSection';

function formatTimestamp(value: string): string {
  return dayjs(value).format('YYYY-MM-DD HH:mm');
}

function SectionEmptyState({ testId, message }: { testId: string; message: string }) {
  return (
    <Text data-testid={testId} c="dimmed">
      {message}
    </Text>
  );
}

export function ClientDetailRoute() {
  const { clientId } = useParams();
  const { data, error, isLoading, mutate } = useClientDetail(clientId);

  if (isLoading) {
    return <Text>Loading client…</Text>;
  }

  if (error) {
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

      <Tabs defaultValue="overview">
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
          {roles.length > 0 ? (
            <Text>{roles.length} role(s) assigned</Text>
          ) : (
            <SectionEmptyState testId="roles-empty-state" message="No roles assigned to this client." />
          )}
        </Tabs.Panel>

        <Tabs.Panel value="path-rules" pt="md">
          {pathRules.length > 0 ? (
            <Text>{pathRules.length} path rule(s)</Text>
          ) : (
            <SectionEmptyState
              testId="path-rules-empty-state"
              message="No path rules granted for this client."
            />
          )}
        </Tabs.Panel>

        <Tabs.Panel value="api-keys" pt="md">
          {apiKeys.length > 0 ? (
            <Text>{apiKeys.length} API key(s)</Text>
          ) : (
            <SectionEmptyState testId="api-keys-empty-state" message="No API keys for this client." />
          )}
        </Tabs.Panel>

        <Tabs.Panel value="credentials" pt="md">
          <SectionEmptyState
            testId="credentials-empty-state"
            message="No credentials for this client."
          />
        </Tabs.Panel>

        <Tabs.Panel value="sessions" pt="md">
          <SectionEmptyState testId="sessions-empty-state" message="No active sessions." />
        </Tabs.Panel>
      </Tabs>
    </Stack>
  );
}
