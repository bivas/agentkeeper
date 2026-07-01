import { Button, Group, Modal, Text, TextInput } from '@mantine/core';
import { useEffect, useState } from 'react';

import { useRevoke } from '../api/useRevoke';
import type { FilterState } from '../filters';

type RevokeAllModalProps = {
  opened: boolean;
  onClose: () => void;
  clientId: string;
  clientName: string;
  filters: FilterState;
};

export function RevokeAllModal({
  opened,
  onClose,
  clientId,
  clientName,
  filters,
}: RevokeAllModalProps) {
  const { client: revokeAll } = useRevoke(filters);
  const [typed, setTyped] = useState('');
  const [loading, setLoading] = useState(false);

  const confirmEnabled = typed === clientName;

  useEffect(() => {
    if (!opened) {
      setTyped('');
    }
  }, [opened]);

  const handleConfirm = async () => {
    if (!confirmEnabled) {
      return;
    }

    setLoading(true);
    try {
      await revokeAll(clientId);
      onClose();
    } catch {
      // Failure notification handled in useRevoke.
    } finally {
      setLoading(false);
    }
  };

  return (
    <Modal
      opened={opened}
      onClose={onClose}
      title={`Revoke all sessions for ${clientName}`}
    >
      <Text size="sm">
        This will revoke every active session for <strong>{clientName}</strong>. Type the
        client name exactly to confirm.
      </Text>
      <TextInput
        mt="md"
        label="Client name"
        value={typed}
        onChange={(event) => setTyped(event.currentTarget.value)}
        disabled={loading}
      />
      <Group justify="flex-end" mt="md">
        <Button variant="default" onClick={onClose} disabled={loading}>
          Cancel
        </Button>
        <Button
          color="red"
          disabled={!confirmEnabled}
          loading={loading}
          onClick={() => void handleConfirm()}
        >
          Revoke all
        </Button>
      </Group>
    </Modal>
  );
}
