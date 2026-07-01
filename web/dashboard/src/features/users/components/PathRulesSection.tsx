import { Button, Group, Stack, Table, Text, TextInput } from '@mantine/core';
import dayjs from 'dayjs';
import { useState } from 'react';

import { ConfirmDialog } from '../../../components/ConfirmDialog';
import { runMutation } from '../../../lib/api/mutate';
import { grantPathRule, revokePathRule } from '../api';
import type { PathRule } from '../schemas';

type PathRulesSectionProps = {
  clientId: string;
  pathRules: PathRule[];
  revalidate: () => Promise<unknown>;
};

function formatTimestamp(value: string): string {
  return dayjs(value).format('YYYY-MM-DD HH:mm');
}

export function PathRulesSection({ clientId, pathRules, revalidate }: PathRulesSectionProps) {
  const [pattern, setPattern] = useState('');
  const [revokeTarget, setRevokeTarget] = useState<PathRule | null>(null);
  const [granting, setGranting] = useState(false);

  const handleGrant = async () => {
    const trimmed = pattern.trim();
    if (!trimmed) {
      return;
    }

    setGranting(true);

    await runMutation({
      action: 'grant path rule',
      run: () => grantPathRule(clientId, trimmed),
      revalidate,
      successMessage: 'Path rule granted',
      onSuccess: () => {
        setPattern('');
      },
    });

    setGranting(false);
  };

  const handleRevoke = async () => {
    if (!revokeTarget) {
      return;
    }

    const ruleId = revokeTarget.id;

    await runMutation({
      action: 'revoke path rule',
      run: () => revokePathRule(clientId, ruleId),
      revalidate,
      successMessage: 'Path rule revoked',
      onSuccess: () => {
        setRevokeTarget(null);
      },
    });
  };

  return (
    <Stack gap="md">
      <Group align="flex-end">
        <TextInput
          label="Path pattern"
          aria-label="Path pattern"
          placeholder="/api/**"
          value={pattern}
          onChange={(event) => setPattern(event.currentTarget.value)}
          style={{ flex: 1 }}
        />
        <Button
          loading={granting}
          disabled={!pattern.trim()}
          onClick={() => void handleGrant()}
        >
          Grant path rule
        </Button>
      </Group>

      {pathRules.length === 0 ? (
        <Text data-testid="path-rules-empty-state" c="dimmed">
          No path rules granted for this client.
        </Text>
      ) : (
        <Table>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Pattern</Table.Th>
              <Table.Th>Type</Table.Th>
              <Table.Th>Effect</Table.Th>
              <Table.Th>Granted</Table.Th>
              <Table.Th />
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {pathRules.map((rule) => (
              <Table.Tr key={rule.id}>
                <Table.Td>{rule.pattern}</Table.Td>
                <Table.Td>{rule.patternType}</Table.Td>
                <Table.Td>{rule.effect}</Table.Td>
                <Table.Td>{formatTimestamp(rule.createdAt)}</Table.Td>
                <Table.Td>
                  <Button
                    variant="light"
                    color="red"
                    size="xs"
                    aria-label={`Revoke path rule ${rule.pattern}`}
                    onClick={() => setRevokeTarget(rule)}
                  >
                    Revoke
                  </Button>
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      )}

      <ConfirmDialog
        opened={revokeTarget !== null}
        title="Revoke path rule"
        message={`Remove the path rule "${revokeTarget?.pattern ?? ''}"?`}
        confirmLabel="Revoke"
        onConfirm={handleRevoke}
        onClose={() => setRevokeTarget(null)}
      />
    </Stack>
  );
}
