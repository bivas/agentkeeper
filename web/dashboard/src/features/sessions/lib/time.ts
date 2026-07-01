import dayjs from 'dayjs';
import relativeTime from 'dayjs/plugin/relativeTime';

dayjs.extend(relativeTime);

/** Shared 1s tick interval for live expiry countdowns (research R8). */
export const LIVE_TICK_MS = 1000;

/**
 * Floors `Date.now()` to the nearest `bucketMs` boundary so callers that build
 * derived values (e.g. SWR cache keys) from "now" agree on the same value
 * within a bucket, instead of producing a new value on every invocation.
 */
export function bucketedNowMs(bucketMs = 60_000): number {
  return Math.floor(Date.now() / bucketMs) * bucketMs;
}

export function formatAbsolute(iso: string): string {
  return dayjs(iso).format('YYYY-MM-DD HH:mm:ss');
}

export function formatRelative(iso: string, nowMs?: number): string {
  const reference = nowMs === undefined ? dayjs() : dayjs(nowMs);
  return dayjs(iso).from(reference);
}

export function expiryCountdown(expiresAt: string, nowMs: number): string {
  const diffMs = dayjs(expiresAt).diff(nowMs);

  if (diffMs <= 0) {
    return 'expired';
  }

  const totalSeconds = Math.floor(diffMs / 1000);
  const hours = Math.floor(totalSeconds / 3600);
  const minutes = Math.floor((totalSeconds % 3600) / 60);
  const seconds = totalSeconds % 60;

  if (hours > 0) {
    return `${hours}h ${minutes}m ${seconds}s`;
  }

  if (minutes > 0) {
    return `${minutes}m ${seconds}s`;
  }

  return `${seconds}s`;
}
