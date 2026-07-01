import { Alert, Stack, Title } from '@mantine/core';

import { useFilterState } from '../../lib/url/filterState';
import { AuditFilters } from './components/AuditFilters';
import { AuditTable } from './components/AuditTable';
import { AuditToolbar } from './components/AuditToolbar';
import { SavedViewsBar } from './components/SavedViewsBar';
import { auditFilterDefaults, validateRange } from './filters';
import { useAuditEvents } from './hooks/useAuditEvents';
import { useLiveTail } from './hooks/useLiveTail';
import { useOperator } from './hooks/useOperator';
import { AuditFilterSchema } from './schemas';

export default function AuditPage() {
  const [filters, setFilters] = useFilterState(AuditFilterSchema, auditFilterDefaults);
  const { operatorScope, error: operatorError } = useOperator();
  const rangeResult = validateRange(filters);
  const rangeError = 'error' in rangeResult ? rangeResult.error : undefined;

  const { items, loadedCount, elapsedMs, hasMore, seedCursor, isLoading, error, loadMore, mutate } =
    useAuditEvents(filters);
  const liveTail = useLiveTail(filters, seedCursor);

  return (
    <Stack gap="md">
      <Title order={2}>Audit</Title>
      {operatorError ? (
        <Alert color="yellow" title="Couldn't verify your identity">
          Saved views may not be scoped correctly and could be shared with other unidentified
          operators until this is resolved: {operatorError.message}
        </Alert>
      ) : null}
      <AuditFilters
        filters={filters}
        onChange={(next) => {
          setFilters(next);
        }}
      />
      <SavedViewsBar
        operatorScope={operatorScope}
        filters={filters}
        onApply={(next) => {
          setFilters(next);
        }}
      />
      {rangeError ? (
        <Alert color="red" title="Invalid time range">
          {rangeError}
        </Alert>
      ) : null}
      <AuditToolbar
        loadedCount={loadedCount}
        hasMore={hasMore}
        elapsedMs={elapsedMs}
        filters={filters}
        liveTailEnabled={liveTail.enabled}
        onLiveTailChange={(enabled) => {
          if (enabled) {
            const displayedIds = [
              ...liveTail.prependedItems.map((event) => event.id),
              ...items.map((event) => event.id),
            ];
            liveTail.enable(displayedIds);
          } else {
            liveTail.disable();
          }
        }}
      />
      {!rangeError ? (
        <AuditTable
          items={items}
          isLoading={isLoading}
          error={error}
          hasMore={hasMore}
          onLoadMore={loadMore}
          onGroupByCorrelation={(correlationId) => {
            setFilters({ ...filters, correlation_id: correlationId });
          }}
          livePrependedItems={liveTail.prependedItems}
          liveTailError={liveTail.error}
          onRetry={() => {
            void mutate(undefined, { revalidate: true });
          }}
          onLiveTailRetry={liveTail.retry}
        />
      ) : null}
    </Stack>
  );
}
