import dayjs from 'dayjs';

import type { AuditFilter } from './schemas';
import { RangePresetSchema } from './schemas';

const SEVEN_DAYS_MS = 7 * 24 * 60 * 60 * 1000;

export const auditFilterDefaults: AuditFilter = {
  actor_type: '',
  actor_id: '',
  actor_name: '',
  action: '',
  target_type: '',
  target_id: '',
  target_name: '',
  result_status: '',
  correlation_id: '',
  source_service: '',
  range: '24h',
  start: '',
  end: '',
};

export type ResolvedRange = { start: string; end: string };
export type RangeValidationError = { error: string };

export function validateRange(
  filter: AuditFilter,
): ResolvedRange | RangeValidationError {
  const range = filter.range || '24h';

  if (!RangePresetSchema.safeParse(range).success) {
    return { error: 'Invalid time range preset' };
  }

  let start: dayjs.Dayjs;
  let end: dayjs.Dayjs;

  if (range === 'custom') {
    if (!filter.start || !filter.end) {
      return { error: 'Custom time range requires start and end' };
    }

    start = dayjs(filter.start);
    end = dayjs(filter.end);

    if (!start.isValid() || !end.isValid()) {
      return { error: 'Invalid custom time range' };
    }
  } else {
    end = dayjs();

    switch (range) {
      case '1h':
        start = end.subtract(1, 'hour');
        break;
      case '6h':
        start = end.subtract(6, 'hour');
        break;
      case '24h':
        start = end.subtract(24, 'hour');
        break;
      case '7d':
        start = end.subtract(7, 'day');
        break;
      default:
        start = end.subtract(24, 'hour');
    }
  }

  if (start.isAfter(end)) {
    return { error: 'Start time must be before end time' };
  }

  if (end.diff(start) > SEVEN_DAYS_MS) {
    return { error: 'Time range cannot exceed 7 days' };
  }

  return {
    start: start.toISOString(),
    end: end.toISOString(),
  };
}
