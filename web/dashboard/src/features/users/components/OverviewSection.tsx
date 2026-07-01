import { Stack, Table, Text } from '@mantine/core';

type OverviewSectionProps = {
  metadata: Record<string, string>;
  activeSessionCount: number;
  activeSessionCountCapped: boolean;
};

function formatSessionCount(count: number, capped: boolean): string {
  if (capped) {
    return `${count}+`;
  }

  return String(count);
}

export function OverviewSection({
  metadata,
  activeSessionCount,
  activeSessionCountCapped,
}: OverviewSectionProps) {
  const metadataEntries = Object.entries(metadata);
  const hasMetadata = metadataEntries.length > 0;

  return (
    <Stack gap="md">
      <div>
        <Text fw={500} mb="xs">
          Active sessions
        </Text>
        <Text>{formatSessionCount(activeSessionCount, activeSessionCountCapped)}</Text>
      </div>

      <div>
        <Text fw={500} mb="xs">
          Metadata
        </Text>
        {hasMetadata ? (
          <Table>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>Key</Table.Th>
                <Table.Th>Value</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {metadataEntries.map(([key, value]) => (
                <Table.Tr key={key}>
                  <Table.Td>{key}</Table.Td>
                  <Table.Td>{value}</Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        ) : (
          <Text data-testid="overview-empty-state" c="dimmed">
            No metadata configured for this client.
          </Text>
        )}
      </div>
    </Stack>
  );
}
