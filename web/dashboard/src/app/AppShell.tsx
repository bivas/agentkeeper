import { AppShell as MantineAppShell, Group, NavLink, Text } from '@mantine/core';
import { IconCalendar, IconClipboardList, IconUsers } from '@tabler/icons-react';
import { Link, Outlet, useLocation } from 'react-router-dom';

import { OperatorIdentity } from './OperatorIdentity';

const NAV_ITEMS = [
  { path: '/users', label: 'Users', icon: IconUsers },
  { path: '/sessions', label: 'Sessions', icon: IconCalendar },
  { path: '/audit', label: 'Audit', icon: IconClipboardList },
] as const;

const ROUTE_LABELS: Record<string, string> = {
  '/users': 'Users',
  '/sessions': 'Sessions',
  '/audit': 'Audit',
};

export function AppShell() {
  const location = useLocation();
  const breadcrumbLabel = ROUTE_LABELS[location.pathname] ?? 'Not found';

  return (
    <MantineAppShell header={{ height: 60 }} navbar={{ width: 240, breakpoint: 'sm' }} padding="md">
      <MantineAppShell.Header>
        <Group h="100%" px="md" justify="space-between">
          <Text data-testid="breadcrumb">{breadcrumbLabel}</Text>
          <OperatorIdentity />
        </Group>
      </MantineAppShell.Header>

      <MantineAppShell.Navbar p="md">
        {NAV_ITEMS.map(({ path, label, icon: Icon }) => (
          <NavLink
            key={path}
            component={Link}
            to={path}
            label={label}
            leftSection={<Icon size={16} stroke={1.5} />}
            active={location.pathname === path}
          />
        ))}
      </MantineAppShell.Navbar>

      <MantineAppShell.Main>
        <Outlet />
      </MantineAppShell.Main>
    </MantineAppShell>
  );
}
