import { Alert, Stack, Title } from '@mantine/core';

import { useFilterState } from '../../lib/url/filterState';
import { AuditFilters } from './components/AuditFilters';
import { AuditTable } from './components/AuditTable';
import { AuditToolbar } from './components/AuditToolbar';
import { auditFilterDefaults, validateRange } from './filters';
import { useAuditEvents } from './hooks/useAuditEvents';
import { AuditFilterSchema } from './schemas';

export default function AuditPage() {
  const [filters, setFilters] = useFilterState(AuditFilterSchema, auditFilterDefaults);
  const rangeResult = validateRange(filters);
  const rangeError = 'error' in rangeResult ? rangeResult.error : undefined;

  const { items, loadedCount, elapsedMs, hasMore, isLoading, error, loadMore, mutate } =
    useAuditEvents(filters);

  return (
    <Stack gap="md">
      <Title order={2}>Audit</Title>
      <AuditFilters
        filters={filters}
        onChange={(next) => {
          setFilters(next);
        }}
      />
      {rangeError ? (
        <Alert color="red" title="Invalid time range">
          {rangeError}
        </Alert>
      ) : null}
      <AuditToolbar loadedCount={loadedCount} hasMore={hasMore} elapsedMs={elapsedMs} />
      {!rangeError ? (
        <AuditTable
          items={items}
          isLoading={isLoading}
          error={error}
          hasMore={hasMore}
          onLoadMore={loadMore}
          onSelectRow={() => {}}
          onGroupByCorrelation={(correlationId) => {
            setFilters({ ...filters, correlation_id: correlationId });
          }}
          onRetry={() => {
            void mutate(undefined, { revalidate: true });
          }}
        />
      ) : null}
    </Stack>
  );
}
