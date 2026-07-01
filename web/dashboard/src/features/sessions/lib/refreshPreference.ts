import { liveRefreshChoicesMs } from '../../../config/runtime';
import { getPreference, setPreference } from '../../../lib/storage/preferences';

const PREFERENCE_KEY = 'sess-refresh';
const DEFAULT_REFRESH_MS = 15000;

const ALLOWED_REFRESH_MS = new Set<number>([...liveRefreshChoicesMs, 0]);

export function getRefreshIntervalMs(): number {
  const stored = getPreference(PREFERENCE_KEY, DEFAULT_REFRESH_MS);

  if (typeof stored === 'number' && ALLOWED_REFRESH_MS.has(stored)) {
    return stored;
  }

  return DEFAULT_REFRESH_MS;
}

export function setRefreshIntervalMs(ms: number): void {
  if (!ALLOWED_REFRESH_MS.has(ms)) {
    return;
  }

  setPreference(PREFERENCE_KEY, ms);
}
