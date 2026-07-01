import { Button, Group, Modal, Stack, Text, TextInput } from '@mantine/core';
import { useEffect, useState } from 'react';

type TypedConfirmationDialogProps = {
  opened: boolean;
  title: string;
  expected: string;
  prompt: string;
  confirmLabel: string;
  destructive?: boolean;
  onConfirm: () => void | Promise<void>;
  onClose: () => void;
};

export function TypedConfirmationDialog({
  opened,
  title,
  expected,
  prompt,
  confirmLabel,
  destructive = true,
  onConfirm,
  onClose,
}: TypedConfirmationDialogProps) {
  const [typed, setTyped] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const confirmed = typed === expected;

  useEffect(() => {
    if (!opened) {
      setTyped('');
      setSubmitting(false);
    }
  }, [opened]);

  const handleClose = () => {
    setTyped('');
    onClose();
  };

  const handleConfirm = async () => {
    if (!confirmed || submitting) {
      return;
    }

    setSubmitting(true);

    try {
      await onConfirm();
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal opened={opened} onClose={handleClose} title={title}>
      <Stack gap="md">
        <Text>{prompt}</Text>
        <TextInput
          aria-label={prompt}
          value={typed}
          onChange={(event) => setTyped(event.currentTarget.value)}
          disabled={submitting}
        />
        <Group justify="flex-end">
          <Button variant="default" onClick={handleClose} disabled={submitting}>
            Cancel
          </Button>
          <Button
            color={destructive ? 'red' : undefined}
            loading={submitting}
            disabled={!confirmed}
            onClick={() => void handleConfirm()}
          >
            {confirmLabel}
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
}
