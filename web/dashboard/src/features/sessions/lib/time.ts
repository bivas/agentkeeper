import dayjs from 'dayjs';
import relativeTime from 'dayjs/plugin/relativeTime';

dayjs.extend(relativeTime);

/** Shared 1s tick interval for live expiry countdowns (research R8). */
export const LIVE_TICK_MS = 1000;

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
