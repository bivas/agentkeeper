import { useMemo } from 'react';
import useSWRInfinite from 'swr/infinite';

import { fetcher } from '../../../lib/api/fetcher';
import { buildEventsKey } from '../api';
import { validateRange } from '../filters';
import { AuditEventsResponseSchema, type AuditEventsResponse, type AuditFilter } from '../schemas';

export function useAuditEvents(filters: AuditFilter) {
  const frozenRange = useMemo(() => {
    const resolved = validateRange(filters);
    return 'error' in resolved ? null : resolved;
  }, [filters]);

  const { data, error, isLoading, size, setSize, mutate } = useSWRInfinite(
    (pageIndex, previousPageData: AuditEventsResponse | null) => {
      if (!frozenRange) {
        return null;
      }

      if (pageIndex > 0) {
        if (!previousPageData || previousPageData.next_cursor === '') {
          return null;
        }
        return buildEventsKey(filters, previousPageData.next_cursor, frozenRange);
      }

      return buildEventsKey(filters, undefined, frozenRange);
    },
    (url: string) => fetcher(url, AuditEventsResponseSchema),
    { revalidateFirstPage: false },
  );

  const pages = data ?? [];
  const items = pages.flatMap((page) => page.items);
  const latestPage = pages.at(-1);
  const elapsedMs = latestPage?.elapsed_ms ?? 0;
  const hasMore = latestPage ? latestPage.next_cursor !== '' : false;

  return {
    items,
    loadedCount: items.length,
    elapsedMs,
    hasMore,
    seedCursor: latestPage?.next_cursor ?? '',
    isLoading: isLoading && pages.length === 0,
    error: error as Error | undefined,
    loadMore: () => {
      void setSize(size + 1);
    },
    mutate,
  };
}
