import { useCallback, useEffect, useMemo, useRef, useState } from 'react';

import { fetcher } from '../../../lib/api/fetcher';
import { buildLiveTailUrl } from '../api';
import { validateRange } from '../filters';
import { AuditEventsResponseSchema, type AuditEvent, type AuditFilter } from '../schemas';

export const LIVE_TAIL_POLL_MS = 2000;
export const LIVE_TAIL_AUTO_OFF_MS = 600_000;

export function useLiveTail(filters: AuditFilter, seedCursor: string) {
  const [enabled, setEnabled] = useState(false);
  const [prependedItems, setPrependedItems] = useState<AuditEvent[]>([]);
  const [error, setError] = useState<Error | undefined>();

  const markerRef = useRef('');
  const seenIdsRef = useRef<Set<string>>(new Set());
  const intervalRef = useRef<ReturnType<typeof setInterval> | null>(null);
  const timeoutRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const filtersRef = useRef(filters);
  const seedCursorRef = useRef(seedCursor);

  filtersRef.current = filters;
  seedCursorRef.current = seedCursor;

  const frozenRange = useMemo(() => {
    const resolved = validateRange(filters);
    return 'error' in resolved ? null : resolved;
  }, [filters]);
  const frozenRangeRef = useRef(frozenRange);
  frozenRangeRef.current = frozenRange;

  const clearTimers = useCallback(() => {
    if (intervalRef.current !== null) {
      clearInterval(intervalRef.current);
      intervalRef.current = null;
    }
    if (timeoutRef.current !== null) {
      clearTimeout(timeoutRef.current);
      timeoutRef.current = null;
    }
  }, []);

  const poll = useCallback(async () => {
    const range = frozenRangeRef.current;
    if (!range) {
      return;
    }

    const url = buildLiveTailUrl(filtersRef.current, markerRef.current, range);
    if (!url) {
      return;
    }

    try {
      const response = await fetcher(url, AuditEventsResponseSchema);
      markerRef.current = response.next_cursor;
      setError(undefined);

      const newItems = response.items.filter((item) => !seenIdsRef.current.has(item.id));
      if (newItems.length > 0) {
        for (const item of newItems) {
          seenIdsRef.current.add(item.id);
        }
        setPrependedItems((prev) => [...newItems, ...prev]);
      }
    } catch (err) {
      setError(err instanceof Error ? err : new Error('Live tail poll failed'));
    }
  }, []);

  const startTimers = useCallback(() => {
    clearTimers();
    intervalRef.current = setInterval(() => {
      void poll();
    }, LIVE_TAIL_POLL_MS);
    timeoutRef.current = setTimeout(() => {
      clearTimers();
      setEnabled(false);
    }, LIVE_TAIL_AUTO_OFF_MS);
  }, [clearTimers, poll]);

  const enable = useCallback(
    (displayedIds: string[]) => {
      markerRef.current = seedCursorRef.current;
      seenIdsRef.current = new Set(displayedIds);
      setPrependedItems([]);
      setError(undefined);
      setEnabled(true);
      startTimers();
    },
    [startTimers],
  );

  const disable = useCallback(() => {
    clearTimers();
    setEnabled(false);
  }, [clearTimers]);

  const retry = useCallback(() => {
    setError(undefined);
    void poll();
  }, [poll]);

  useEffect(() => {
    return () => {
      clearTimers();
    };
  }, [clearTimers]);

  return {
    enabled,
    prependedItems,
    error,
    enable,
    disable,
    retry,
  };
}
