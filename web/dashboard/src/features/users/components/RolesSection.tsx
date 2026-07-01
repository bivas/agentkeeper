import { Button, Group, NativeSelect, Stack, Table, Text } from '@mantine/core';
import dayjs from 'dayjs';
import { useState } from 'react';

import { ConfirmDialog } from '../../../components/ConfirmDialog';
import { runMutation } from '../../../lib/api/mutate';
import { assignRole, revokeRole, useRoles } from '../api';
import type { RoleRef } from '../schemas';

type RolesSectionProps = {
  clientId: string;
  roles: RoleRef[];
  revalidate: () => Promise<unknown>;
};

function formatTimestamp(value: string): string {
  return dayjs(value).format('YYYY-MM-DD HH:mm');
}

export function RolesSection({ clientId, roles, revalidate }: RolesSectionProps) {
  const { data: catalog, error, isLoading, mutate } = useRoles();
  const [selectedRoleId, setSelectedRoleId] = useState<string | null>(null);
  const [revokeTarget, setRevokeTarget] = useState<RoleRef | null>(null);
  const [assigning, setAssigning] = useState(false);

  const handleAssign = async () => {
    if (!selectedRoleId) {
      return;
    }

    setAssigning(true);

    await runMutation({
      action: 'assign role',
      run: () => assignRole(clientId, selectedRoleId),
      revalidate,
      successMessage: 'Role assigned',
      onSuccess: () => {
        setSelectedRoleId(null);
      },
    });

    setAssigning(false);
  };

  const handleRevoke = async () => {
    if (!revokeTarget) {
      return;
    }

    const roleId = revokeTarget.id;

    await runMutation({
      action: 'revoke role',
      run: () => revokeRole(clientId, roleId),
      revalidate,
      successMessage: 'Role revoked',
      onSuccess: () => {
        setRevokeTarget(null);
      },
    });
  };

  if (isLoading) {
    return <Text>Loading roles catalog…</Text>;
  }

  if (error) {
    return (
      <Stack data-testid="roles-catalog-error-state" gap="sm">
        <Text c="red">Failed to load available roles.</Text>
        <Button variant="light" onClick={() => void mutate()}>
          Retry
        </Button>
      </Stack>
    );
  }

  const catalogRoles = catalog?.roles ?? [];
  const selectData = [
    { value: '', label: 'Select a role', disabled: true },
    ...catalogRoles.map((role) => ({ value: role.id, label: role.name })),
  ];

  return (
    <Stack gap="md">
      <Group align="flex-end">
        <NativeSelect
          label="Assign role"
          aria-label="Assign role"
          data={selectData}
          value={selectedRoleId ?? ''}
          onChange={(event) => {
            const value = event.currentTarget.value;
            setSelectedRoleId(value || null);
          }}
          style={{ flex: 1 }}
        />
        <Button
          loading={assigning}
          disabled={!selectedRoleId}
          onClick={() => void handleAssign()}
        >
          Assign role
        </Button>
      </Group>

      {roles.length === 0 ? (
        <Text data-testid="roles-empty-state" c="dimmed">
          No roles assigned to this client.
        </Text>
      ) : (
        <Table>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Name</Table.Th>
              <Table.Th>Assigned</Table.Th>
              <Table.Th />
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {roles.map((role) => (
              <Table.Tr key={role.id}>
                <Table.Td>{role.name}</Table.Td>
                <Table.Td>{formatTimestamp(role.createdAt)}</Table.Td>
                <Table.Td>
                  <Button
                    variant="light"
                    color="red"
                    size="xs"
                    aria-label={`Revoke role ${role.name}`}
                    onClick={() => setRevokeTarget(role)}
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
        title="Revoke role"
        message={`Remove the "${revokeTarget?.name ?? ''}" role from this client?`}
        confirmLabel="Revoke"
        onConfirm={handleRevoke}
        onClose={() => setRevokeTarget(null)}
      />
    </Stack>
  );
}
