import { Button, Checkbox, Group, Stack, TextInput, Title } from '@mantine/core';
import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';

import { useFilterState } from '../../lib/url/filterState';
import { useClients } from './api';
import { ClientTable } from './components/ClientTable';
import { RegisterClientDialog } from './components/RegisterClientDialog';
import {
  ClientListFilterSchema,
  clientListFilterDefaults,
  type ClientListFilters,
} from './filters';

const STATUS_OPTIONS = ['active', 'suspended', 'deleted'] as const;

function toggleStatus(current: ClientListFilters['status'], status: (typeof STATUS_OPTIONS)[number]) {
  return current.includes(status)
    ? current.filter((value) => value !== status)
    : [...current, status];
}

export function UsersListRoute() {
  const navigate = useNavigate();
  const [filters, setFilters] = useFilterState(ClientListFilterSchema, clientListFilterDefaults);
  const [cursor, setCursor] = useState('');
  const [cursorStack, setCursorStack] = useState<string[]>(['']);
  const [registerOpen, setRegisterOpen] = useState(false);
  const statusKey = filters.status.join('|');

  useEffect(() => {
    setCursor('');
    setCursorStack(['']);
  }, [filters.name, statusKey]);

  const { data, error, isLoading, mutate } = useClients(filters, cursor);

  const handleNext = () => {
    if (!data?.nextCursor) {
      return;
    }

    setCursorStack((current) => [...current, data.nextCursor]);
    setCursor(data.nextCursor);
  };

  const handlePrevious = () => {
    if (cursorStack.length <= 1) {
      return;
    }

    const nextStack = cursorStack.slice(0, -1);
    setCursorStack(nextStack);
    setCursor(nextStack[nextStack.length - 1] ?? '');
  };

  return (
    <Stack gap="md">
      <Group justify="space-between" align="center">
        <Title order={2}>Users</Title>
        <Button onClick={() => setRegisterOpen(true)}>Register</Button>
      </Group>

      <Group align="flex-end">
        <TextInput
          label="Search by name"
          value={filters.name}
          onChange={(event) => setFilters({ name: event.currentTarget.value })}
          style={{ flex: 1 }}
        />

        <fieldset>
          <legend>Status</legend>
          <Group gap="sm">
            {STATUS_OPTIONS.map((status) => (
              <Checkbox
                key={status}
                label={status}
                checked={filters.status.includes(status)}
                onChange={() => setFilters({ status: toggleStatus(filters.status, status) })}
              />
            ))}
          </Group>
        </fieldset>
      </Group>

      <ClientTable
        clients={data?.clients ?? []}
        nextCursor={data?.nextCursor ?? ''}
        hasPreviousPage={cursorStack.length > 1}
        loading={isLoading}
        error={error}
        onRetry={() => {
          void mutate();
        }}
        onNext={handleNext}
        onPrevious={handlePrevious}
        onRowActivate={(clientId) => {
          void navigate(`/users/${clientId}`);
        }}
      />

      <RegisterClientDialog
        opened={registerOpen}
        onClose={() => setRegisterOpen(false)}
        revalidate={() => mutate()}
      />
    </Stack>
  );
}
