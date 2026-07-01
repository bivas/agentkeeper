import { Button, Group, Modal, Text } from '@mantine/core';
import { useState } from 'react';

import { useRevoke } from '../api/useRevoke';
import type { FilterState } from '../filters';

type RevokeSessionModalProps = {
  opened: boolean;
  onClose: () => void;
  sessionId: string;
  clientId: string;
  filters: FilterState;
  /** Called after a successful revoke, in addition to onClose (e.g. to also close a parent drawer). */
  onRevoked?: () => void;
};

export function RevokeSessionModal({
  opened,
  onClose,
  sessionId,
  clientId,
  filters,
  onRevoked,
}: RevokeSessionModalProps) {
  const { session: revokeSession } = useRevoke(filters);
  const [loading, setLoading] = useState(false);

  const handleConfirm = async () => {
    setLoading(true);
    try {
      await revokeSession(sessionId, clientId);
      onClose();
      onRevoked?.();
    } catch {
      // Failure notification handled in useRevoke.
    } finally {
      setLoading(false);
    }
  };

  return (
    <Modal opened={opened} onClose={onClose} title="Revoke session">
      <Text size="sm">
        Are you sure you want to revoke this session? This action cannot be undone.
      </Text>
      <Group justify="flex-end" mt="md">
        <Button variant="default" onClick={onClose} disabled={loading}>
          Cancel
        </Button>
        <Button color="red" loading={loading} onClick={() => void handleConfirm()}>
          Revoke
        </Button>
      </Group>
    </Modal>
  );
}
