import { Badge, Button, Group, Stack, Tabs, Text, Title } from '@mantine/core';
import dayjs from 'dayjs';
import { useParams } from 'react-router-dom';

import { CopyableId } from '../../components/CopyableId';
import { useClientDetail } from './api';
import { ApiKeysSection } from './components/ApiKeysSection';
import { CredentialsSection } from './components/CredentialsSection';
import { OverviewSection } from './components/OverviewSection';
import { PathRulesSection } from './components/PathRulesSection';
import { RolesSection } from './components/RolesSection';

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
          <SectionEmptyState testId="sessions-empty-state" message="No active sessions." />
        </Tabs.Panel>
      </Tabs>
    </Stack>
  );
}
