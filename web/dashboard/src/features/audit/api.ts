import { apiBasePath } from '../../config/runtime';

import { validateRange, type ResolvedRange } from './filters';
import type { AuditFilter } from './schemas';

const FILTER_PARAM_KEYS = [
  'actor_type',
  'actor_id',
  'actor_name',
  'action',
  'target_type',
  'target_id',
  'target_name',
  'result_status',
  'correlation_id',
  'source_service',
] as const satisfies ReadonlyArray<keyof AuditFilter>;

export function buildEventsKey(
  filters: AuditFilter,
  cursor?: string,
  frozenRange?: ResolvedRange,
): string | null {
  const resolved = frozenRange ?? validateRange(filters);
  if ('error' in resolved) {
    return null;
  }

  const params = new URLSearchParams();
  params.set('start', resolved.start);
  params.set('end', resolved.end);
  params.set('page_size', '50');

  for (const key of FILTER_PARAM_KEYS) {
    const value = filters[key];
    if (value) {
      params.set(key, value);
    }
  }

  if (cursor) {
    params.set('cursor', cursor);
  }

  return `${apiBasePath}/audit/events?${params.toString()}`;
}

export function buildLiveTailUrl(
  filters: AuditFilter,
  afterId: string,
  frozenRange?: ResolvedRange,
): string | null {
  const resolved = frozenRange ?? validateRange(filters);
  if ('error' in resolved) {
    return null;
  }

  const params = new URLSearchParams();
  params.set('start', resolved.start);
  params.set('end', resolved.end);

  for (const key of FILTER_PARAM_KEYS) {
    const value = filters[key];
    if (value) {
      params.set(key, value);
    }
  }

  params.set('after_id', afterId);

  return `${apiBasePath}/audit/events?${params.toString()}`;
}

export type ExportFormat = 'csv' | 'jsonl';

export function buildExportUrl(
  filters: AuditFilter,
  format: ExportFormat,
  frozenRange?: ResolvedRange,
): string | null {
  const resolved = frozenRange ?? validateRange(filters);
  if ('error' in resolved) {
    return null;
  }

  const params = new URLSearchParams();
  params.set('format', format);
  params.set('start', resolved.start);
  params.set('end', resolved.end);

  for (const key of FILTER_PARAM_KEYS) {
    const value = filters[key];
    if (value) {
      params.set(key, value);
    }
  }

  return `${apiBasePath}/audit/events/export?${params.toString()}`;
}
