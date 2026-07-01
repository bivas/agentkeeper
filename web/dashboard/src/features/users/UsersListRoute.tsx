import { Button, Checkbox, Group, Stack, TextInput, Title } from '@mantine/core';
import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';

import { useFilterState } from '../../lib/url/filterState';
import { CLIENT_LIST_PAGE_SIZE, type ClientListSort, useClients } from './api';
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
  const [sort, setSort] = useState<ClientListSort | null>(null);
  const [cursor, setCursor] = useState('');
  const [cursorStack, setCursorStack] = useState<string[]>(['']);
  const [offset, setOffset] = useState(0);
  const [offsetStack, setOffsetStack] = useState<number[]>([0]);
  const [registerOpen, setRegisterOpen] = useState(false);
  const statusKey = filters.status.join('|');
  const usesOffsetPagination = sort !== null;

  useEffect(() => {
    setCursor('');
    setCursorStack(['']);
    setOffset(0);
    setOffsetStack([0]);
  }, [filters.name, statusKey, sort?.sortBy, sort?.sortDir]);

  const { data, error, isLoading, mutate } = useClients(
    filters,
    usesOffsetPagination ? { mode: 'offset', offset } : { mode: 'cursor', cursor },
    sort,
  );

  const handleNext = () => {
    if (!data?.nextCursor) {
      return;
    }

    if (usesOffsetPagination) {
      const nextOffset = offset + CLIENT_LIST_PAGE_SIZE;
      setOffsetStack((current) => [...current, nextOffset]);
      setOffset(nextOffset);
      return;
    }

    setCursorStack((current) => [...current, data.nextCursor]);
    setCursor(data.nextCursor);
  };

  const handlePrevious = () => {
    if (usesOffsetPagination) {
      if (offsetStack.length <= 1) {
        return;
      }

      const nextStack = offsetStack.slice(0, -1);
      setOffsetStack(nextStack);
      setOffset(nextStack[nextStack.length - 1] ?? 0);
      return;
    }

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
        hasPreviousPage={usesOffsetPagination ? offsetStack.length > 1 : cursorStack.length > 1}
        loading={isLoading}
        error={error}
        sort={sort}
        onRetry={() => {
          void mutate();
        }}
        onNext={handleNext}
        onPrevious={handlePrevious}
        onSortChange={setSort}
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
