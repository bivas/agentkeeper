import { ActionIcon, Text, Tooltip } from '@mantine/core';
import { useClipboard } from '@mantine/hooks';
import { IconCheck, IconCopy } from '@tabler/icons-react';

function truncateId(value: string): string {
  if (value.length <= 13) {
    return value;
  }

  return `${value.slice(0, 8)}…${value.slice(-4)}`;
}

type CopyableIdProps = {
  value: string;
  truncate?: boolean;
};

export function CopyableId({ value, truncate = false }: CopyableIdProps) {
  const clipboard = useClipboard({ timeout: 2000 });
  const display = truncate ? truncateId(value) : value;

  return (
    <span data-testid="copyable-id">
      <Text span title={truncate ? value : undefined}>
        {display}
      </Text>{' '}
      <Tooltip label={clipboard.copied ? 'Copied' : 'Copy'}>
        <ActionIcon
          variant="subtle"
          size="sm"
          aria-label="Copy id"
          onClick={(event) => {
            event.stopPropagation();
            void clipboard.copy(value);
          }}
        >
          {clipboard.copied ? <IconCheck size={14} /> : <IconCopy size={14} />}
        </ActionIcon>
      </Tooltip>
      {clipboard.copied ? (
        <Text component="span" role="status" size="xs" c="dimmed" ml={4}>
          Copied
        </Text>
      ) : null}
    </span>
  );
}
