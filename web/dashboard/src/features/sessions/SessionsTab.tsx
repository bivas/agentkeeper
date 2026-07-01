import { Stack, Title } from '@mantine/core';
import { useCallback, useMemo, useState } from 'react';
import { mutate as swrMutate } from 'swr';

import { apiBasePath } from '../../config/runtime';
import { useFilterState } from '../../lib/url/filterState';
import { useSessionGroups } from './api/useSessionGroups';
import type { SessionItem } from './api/schemas';
import { GroupTable } from './components/GroupTable';
import { SessionDrawer } from './components/SessionDrawer';
import { SessionsToolbar } from './components/SessionsToolbar';
import { FilterStateSchema, defaults } from './filters';
import {
  getRefreshIntervalMs,
  setRefreshIntervalMs as persistRefreshIntervalMs,
} from './lib/refreshPreference';

export function SessionsTab() {
  const [filters, setFilters] = useFilterState(FilterStateSchema, defaults);
  const [refreshIntervalMs, setRefreshIntervalMs] = useState(() => getRefreshIntervalMs());
  const { data: groupsData } = useSessionGroups(filters, refreshIntervalMs);

  const clientOptions = useMemo(() => {
    if (!groupsData?.groups) {
      return [];
    }

    const clients = new Map<string, string>();
    for (const group of groupsData.groups) {
      clients.set(group.clientId, group.clientName);
    }

    return [...clients.entries()]
      .sort((left, right) => left[1].localeCompare(right[1]))
      .map(([value, label]) => ({ value, label }));
  }, [groupsData]);
  const [drawerSessionId, setDrawerSessionId] = useState<string | null>(null);
  const [drawerSession, setDrawerSession] = useState<SessionItem | null>(null);

  const handleRefreshIntervalChange = useCallback((ms: number) => {
    setRefreshIntervalMs(ms);
    persistRefreshIntervalMs(ms);
  }, []);

  const handleRefresh = useCallback(() => {
    void swrMutate(
      (key) => typeof key === 'string' && key.startsWith(`${apiBasePath}/sessions`),
    );
  }, []);

  const handleSessionClick = useCallback((session: SessionItem) => {
    setDrawerSessionId(session.sessionId);
    setDrawerSession(session);
  }, []);

  const handleDrawerClose = useCallback(() => {
    setDrawerSessionId(null);
    setDrawerSession(null);
  }, []);

  return (
    <Stack gap="md">
      <Title order={2}>Sessions</Title>
      <SessionsToolbar
        filters={filters}
        onFiltersChange={setFilters}
        clientOptions={clientOptions}
        refreshIntervalMs={refreshIntervalMs}
        onRefreshIntervalChange={handleRefreshIntervalChange}
        onRefresh={handleRefresh}
      />
      <GroupTable
        filters={filters}
        refreshIntervalMs={refreshIntervalMs}
        onSessionClick={handleSessionClick}
      />
      <SessionDrawer
        opened={drawerSessionId !== null}
        onClose={handleDrawerClose}
        session={drawerSession}
        filters={filters}
      />
    </Stack>
  );
}
