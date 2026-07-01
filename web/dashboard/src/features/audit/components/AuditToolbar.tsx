import { Button, Group, Menu, Switch, Text } from '@mantine/core';
import { IconDownload } from '@tabler/icons-react';

import { triggerExport } from '../export';
import type { AuditFilter } from '../schemas';

export function AuditToolbar({
  loadedCount,
  hasMore,
  elapsedMs,
  filters,
  liveTailEnabled,
  onLiveTailChange,
}: {
  loadedCount: number;
  hasMore: boolean;
  elapsedMs: number;
  filters: AuditFilter;
  liveTailEnabled?: boolean;
  onLiveTailChange?(enabled: boolean): void;
}) {
  const eventLabel = loadedCount === 1 ? 'event' : 'events';

  return (
    <Group gap="md">
      <Text size="sm">
        {loadedCount} {eventLabel}
        {hasMore ? ' (more available)' : ''}
      </Text>
      <Text size="sm" c="dimmed">
        {elapsedMs} ms
      </Text>
      {onLiveTailChange ? (
        <Switch
          label="Live tail"
          checked={liveTailEnabled ?? false}
          onChange={(event) => {
            onLiveTailChange(event.currentTarget.checked);
          }}
        />
      ) : null}
      <Menu position="bottom-end">
        <Menu.Target>
          <Button variant="default" leftSection={<IconDownload size={16} />} size="sm">
            Export
          </Button>
        </Menu.Target>
        <Menu.Dropdown>
          <Menu.Item
            onClick={() => {
              triggerExport(filters, 'csv');
            }}
          >
            CSV
          </Menu.Item>
          <Menu.Item
            onClick={() => {
              triggerExport(filters, 'jsonl');
            }}
          >
            JSONL
          </Menu.Item>
        </Menu.Dropdown>
      </Menu>
    </Group>
  );
}
