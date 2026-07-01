import { ActionIcon, Button, Group, Modal, Stack, TextInput } from '@mantine/core';
import { IconPlus, IconTrash } from '@tabler/icons-react';
import { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';

import { runMutation } from '../../../lib/api/mutate';
import { registerClient } from '../api';

type MetadataRow = {
  key: string;
  value: string;
};

type RegisterClientDialogProps = {
  opened: boolean;
  onClose: () => void;
  revalidate?: () => Promise<unknown>;
};

function buildMetadata(rows: MetadataRow[]): Record<string, string> | undefined {
  const entries = rows
    .map((row) => [row.key.trim(), row.value.trim()] as const)
    .filter(([key, value]) => key !== '' && value !== '');

  if (entries.length === 0) {
    return undefined;
  }

  return Object.fromEntries(entries);
}

export function RegisterClientDialog({ opened, onClose, revalidate }: RegisterClientDialogProps) {
  const navigate = useNavigate();
  const [displayName, setDisplayName] = useState('');
  const [metadataRows, setMetadataRows] = useState<MetadataRow[]>([]);
  const [submitting, setSubmitting] = useState(false);
  const wasOpened = useRef(false);

  useEffect(() => {
    if (opened && !wasOpened.current) {
      setDisplayName('');
      setMetadataRows([]);
    }

    wasOpened.current = opened;
  }, [opened]);

  const handleSubmit = async () => {
    setSubmitting(true);

    const metadata = buildMetadata(metadataRows);
    const body = metadata ? { displayName, metadata } : { displayName };

    const outcome = await runMutation({
      action: 'register client',
      run: () => registerClient(body),
      revalidate,
      successMessage: 'Client registered',
      onSuccess: (result) => {
        onClose();
        void navigate(`/users/${result.id}`);
      },
    });

    setSubmitting(false);

    if (!outcome.ok) {
      return;
    }
  };

  const addMetadataRow = () => {
    setMetadataRows((current) => [...current, { key: '', value: '' }]);
  };

  const updateMetadataRow = (index: number, field: 'key' | 'value', value: string) => {
    setMetadataRows((current) =>
      current.map((row, rowIndex) => (rowIndex === index ? { ...row, [field]: value } : row)),
    );
  };

  const removeMetadataRow = (index: number) => {
    setMetadataRows((current) => current.filter((_, rowIndex) => rowIndex !== index));
  };

  return (
    <Modal opened={opened} onClose={onClose} title="Register client">
      <Stack gap="md">
        <TextInput
          label="Display name"
          value={displayName}
          onChange={(event) => setDisplayName(event.currentTarget.value)}
          required
        />

        <Stack gap="xs">
          {metadataRows.map((row, index) => (
            <Group key={index} align="flex-end" wrap="nowrap">
              <TextInput
                label={index === 0 ? 'Metadata' : undefined}
                aria-label="Key"
                placeholder="Key"
                value={row.key}
                onChange={(event) => updateMetadataRow(index, 'key', event.currentTarget.value)}
                style={{ flex: 1 }}
              />
              <TextInput
                aria-label="Value"
                placeholder="Value"
                value={row.value}
                onChange={(event) => updateMetadataRow(index, 'value', event.currentTarget.value)}
                style={{ flex: 1 }}
              />
              <ActionIcon
                variant="subtle"
                color="red"
                aria-label="Remove metadata row"
                onClick={() => removeMetadataRow(index)}
              >
                <IconTrash size={16} />
              </ActionIcon>
            </Group>
          ))}

          <Button
            variant="light"
            leftSection={<IconPlus size={16} />}
            onClick={addMetadataRow}
          >
            Add metadata
          </Button>
        </Stack>

        <Group justify="flex-end">
          <Button variant="default" onClick={onClose} disabled={submitting}>
            Cancel
          </Button>
          <Button onClick={() => void handleSubmit()} loading={submitting}>
            Register
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
}
