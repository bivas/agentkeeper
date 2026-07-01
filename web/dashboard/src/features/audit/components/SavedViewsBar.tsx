import { ActionIcon, Button, Group, Menu, Modal, TextInput } from '@mantine/core';
import { useDisclosure } from '@mantine/hooks';
import { notifications } from '@mantine/notifications';
import { IconDots, IconPencil, IconTrash } from '@tabler/icons-react';
import { useState } from 'react';

import type { AuditFilter } from '../schemas';
import { useSavedViews } from '../hooks/useSavedViews';

export function SavedViewsBar({
  operatorScope,
  filters,
  onApply,
}: {
  operatorScope: string;
  filters: AuditFilter;
  onApply(filters: AuditFilter): void;
}) {
  const { views, save, apply, rename, delete: deleteView } = useSavedViews(operatorScope);
  const [viewName, setViewName] = useState('');
  const [renameTarget, setRenameTarget] = useState<{ id: string; name: string } | null>(null);
  const [renameName, setRenameName] = useState('');
  const [renameOpened, { open: openRename, close: closeRename }] = useDisclosure(false);

  const handleSave = () => {
    const trimmed = viewName.trim();
    if (!trimmed) {
      return;
    }

    const result = save(trimmed, filters);
    if (result.error) {
      notifications.show({
        title: 'Save failed',
        message: result.error,
        color: 'red',
      });
      return;
    }

    setViewName('');
    notifications.show({
      title: 'View saved',
      message: `"${trimmed}" was saved`,
      color: 'green',
    });
  };

  const handleApply = (id: string) => {
    const nextFilters = apply(id);
    if (nextFilters) {
      onApply(nextFilters);
    }
  };

  const startRename = (id: string, currentName: string) => {
    setRenameTarget({ id, name: currentName });
    setRenameName(currentName);
    openRename();
  };

  const handleRename = () => {
    if (!renameTarget) {
      return;
    }

    const trimmed = renameName.trim();
    if (!trimmed) {
      return;
    }

    const result = rename(renameTarget.id, trimmed);
    if (result.error) {
      notifications.show({
        title: 'Rename failed',
        message: result.error,
        color: 'red',
      });
      return;
    }

    closeRename();
    setRenameTarget(null);
    notifications.show({
      title: 'View renamed',
      message: `Renamed to "${trimmed}"`,
      color: 'green',
    });
  };

  const handleDelete = (id: string, name: string) => {
    deleteView(id);
    notifications.show({
      title: 'View deleted',
      message: `"${name}" was removed`,
      color: 'gray',
    });
  };

  return (
    <>
      <Group gap="sm" align="flex-end">
        <TextInput
          label="Saved views"
          placeholder="View name…"
          value={viewName}
          onChange={(event) => {
            setViewName(event.currentTarget.value);
          }}
          size="sm"
          style={{ maxWidth: 200 }}
        />
        <Button size="sm" onClick={handleSave} disabled={!viewName.trim()}>
          Save current view
        </Button>
        {views.map((view) => (
          <Group key={view.id} gap={4}>
            <Button
              size="sm"
              variant="default"
              onClick={() => {
                handleApply(view.id);
              }}
            >
              {view.name}
            </Button>
            <Menu position="bottom-end" withinPortal>
              <Menu.Target>
                <ActionIcon size="sm" variant="subtle" aria-label={`Actions for ${view.name}`}>
                  <IconDots size={14} />
                </ActionIcon>
              </Menu.Target>
              <Menu.Dropdown>
                <Menu.Item
                  leftSection={<IconPencil size={14} />}
                  onClick={() => {
                    startRename(view.id, view.name);
                  }}
                >
                  Rename
                </Menu.Item>
                <Menu.Item
                  color="red"
                  leftSection={<IconTrash size={14} />}
                  onClick={() => {
                    handleDelete(view.id, view.name);
                  }}
                >
                  Delete
                </Menu.Item>
              </Menu.Dropdown>
            </Menu>
          </Group>
        ))}
      </Group>

      <Modal
        opened={renameOpened}
        onClose={closeRename}
        title="Rename saved view"
        size="sm"
      >
        <TextInput
          label="Name"
          value={renameName}
          onChange={(event) => {
            setRenameName(event.currentTarget.value);
          }}
          mb="md"
        />
        <Group justify="flex-end">
          <Button variant="default" onClick={closeRename}>
            Cancel
          </Button>
          <Button onClick={handleRename} disabled={!renameName.trim()}>
            Rename
          </Button>
        </Group>
      </Modal>
    </>
  );
}
