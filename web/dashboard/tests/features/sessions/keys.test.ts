import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { clientSessionsKey, groupedSessionsKey } from '../../../src/features/sessions/api/keys';
import { defaults } from '../../../src/features/sessions/filters';

const CLIENT_ID = '11111111-1111-1111-1111-111111111111';

// Sits mid-minute so a naive (unbucketed) "now" would churn on every call.
const FAKE_NOW_ISO = '2025-06-01T12:00:30.500Z';
const FAKE_NOW_MS = Date.parse(FAKE_NOW_ISO);

afterEach(() => {
  vi.useRealTimers();
});

describe('recent-24h SWR key stability (F1 regression)', () => {
  beforeEach(() => {
    vi.setSystemTime(FAKE_NOW_MS);
  });

  it('produces an identical grouped key across repeated builds within the same bucket', () => {
    const filters = { ...defaults, view: 'recent24h' as const };

    const first = groupedSessionsKey(filters);
    vi.setSystemTime(FAKE_NOW_MS + 5_000);
    const second = groupedSessionsKey(filters);
    vi.setSystemTime(FAKE_NOW_MS + 29_000);
    const third = groupedSessionsKey(filters);

    expect(second).toBe(first);
    expect(third).toBe(first);
  });

  it('produces an identical client-sessions key across repeated builds within the same bucket', () => {
    const filters = { ...defaults, view: 'recent24h' as const };

    const first = clientSessionsKey(CLIENT_ID, filters);
    vi.setSystemTime(FAKE_NOW_MS + 10_000);
    const second = clientSessionsKey(CLIENT_ID, filters);

    expect(second).toBe(first);
  });

  it('changes the key once the clock advances past the bucket boundary', () => {
    const filters = { ...defaults, view: 'recent24h' as const };

    const first = groupedSessionsKey(filters);
    vi.setSystemTime(FAKE_NOW_MS + 60_000);
    const second = groupedSessionsKey(filters);

    expect(second).not.toBe(first);
  });

  it('does not embed a time window at all in the active-only view (unaffected by bucketing)', () => {
    const filters = { ...defaults, view: 'active' as const };

    const first = groupedSessionsKey(filters);
    vi.setSystemTime(FAKE_NOW_MS + 120_000);
    const second = groupedSessionsKey(filters);

    expect(second).toBe(first);
  });
});
