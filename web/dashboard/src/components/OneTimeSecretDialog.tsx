import { ActionIcon, Button, Checkbox, Code, Group, Modal, Stack, Text, Tooltip } from '@mantine/core';
import { useClipboard } from '@mantine/hooks';
import { IconCheck, IconCopy } from '@tabler/icons-react';
import { useEffect, useState } from 'react';

type OneTimeSecretDialogProps = {
  opened: boolean;
  kind: 'apiKey' | 'credential';
  secret: string;
  meta?: { keyPrefix?: string; expiresAt?: string | null };
  onDone: () => void;
};

export function OneTimeSecretDialog({
  opened,
  kind,
  secret,
  meta,
  onDone,
}: OneTimeSecretDialogProps) {
  const [acknowledged, setAcknowledged] = useState(false);
  const clipboard = useClipboard({ timeout: 2000 });

  useEffect(() => {
    if (!opened) {
      setAcknowledged(false);
    }
  }, [opened]);

  const ackLabel =
    kind === 'apiKey' ? 'I have saved this key' : 'I have saved this secret';
  const title = kind === 'apiKey' ? 'API key created' : 'Credential created';

  const handleClose = () => {
    if (acknowledged) {
      onDone();
    }
  };

  return (
    <Modal
      opened={opened}
      onClose={handleClose}
      title={title}
      withCloseButton={false}
      closeOnEscape={acknowledged}
      closeOnClickOutside={acknowledged}
    >
      <Stack gap="md">
        <Text size="sm">
          Copy this value now. It will not be shown again after you dismiss this dialog.
        </Text>

        {meta?.keyPrefix ? (
          <Text size="sm" c="dimmed">
            Prefix: {meta.keyPrefix}
          </Text>
        ) : null}

        {meta?.expiresAt ? (
          <Text size="sm" c="dimmed">
            Expires: {meta.expiresAt}
          </Text>
        ) : null}

        <Group gap="xs" wrap="nowrap">
          <Code
            block
            style={{
              flex: 1,
              backgroundColor: 'var(--mantine-color-dark-7)',
              color: 'var(--mantine-color-yellow-3)',
            }}
          >
            {secret}
          </Code>
          <Tooltip label={clipboard.copied ? 'Copied' : 'Copy'}>
            <ActionIcon
              variant="light"
              aria-label="Copy secret"
              onClick={() => {
                void clipboard.copy(secret);
              }}
            >
              {clipboard.copied ? <IconCheck size={16} /> : <IconCopy size={16} />}
            </ActionIcon>
          </Tooltip>
        </Group>

        <Checkbox
          checked={acknowledged}
          onChange={(event) => setAcknowledged(event.currentTarget.checked)}
          label={ackLabel}
        />

        <Group justify="flex-end">
          <Button disabled={!acknowledged} onClick={onDone}>
            Done
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
}
