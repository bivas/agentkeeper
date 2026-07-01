import { describe, expect, it } from 'vitest';

import { auditFilterDefaults, validateRange } from '../../../src/features/audit/filters';
import { AuditFilterSchema, type AuditFilter, type RangePreset } from '../../../src/features/audit/schemas';
import { parseFilters, serializeFilters } from '../../../src/lib/url/filterState';

const RANGE_PRESETS: RangePreset[] = ['1h', '6h', '24h', '7d', 'custom'];

function roundTrip(filters: AuditFilter): AuditFilter {
  const params = serializeFilters(filters, auditFilterDefaults);
  return parseFilters(params, AuditFilterSchema, auditFilterDefaults);
}

const fullFilter: AuditFilter = {
  actor_type: 'agent',
  actor_id: 'actor-1',
  actor_name: 'Alice Agent',
  action: 'secret.read',
  target_type: 'session',
  target_id: 'sess-abc',
  target_name: 'Session One',
  result_status: 'denied',
  correlation_id: 'corr-789',
  source_service: 'secret-broker',
  range: '7d',
  start: '',
  end: '',
};

describe('Audit filter URL round-trip', () => {
  it('round-trips all 11 structured filter fields', () => {
    expect(roundTrip(fullFilter)).toEqual(fullFilter);
  });

  it.each(RANGE_PRESETS)('round-trips range preset %s', (range) => {
    const filters: AuditFilter =
      range === 'custom'
        ? {
            ...auditFilterDefaults,
            range: 'custom',
            start: '2026-06-25T00:00:00Z',
            end: '2026-06-27T00:00:00Z',
          }
        : { ...auditFilterDefaults, range };

    expect(roundTrip(filters)).toEqual(filters);
  });

  it('serializes the default view to an empty query string', () => {
    const params = serializeFilters(auditFilterDefaults, auditFilterDefaults);
    expect(params.toString()).toBe('');
  });

  it('drops unknown params and malformed field values without crashing', () => {
    const params = new URLSearchParams(
      'unknown_param=foo&actor_type=agent&range=not-a-preset&action=secret.read',
    );

    const parsed = parseFilters(params, AuditFilterSchema, auditFilterDefaults);

    expect(parsed.actor_type).toBe('agent');
    expect(parsed.action).toBe('secret.read');
    expect(parsed.range).toBe('24h');
    expect(parsed).not.toHaveProperty('unknown_param');
  });

  it('parses a cross-tab deep link with target_type and target_id', () => {
    const params = new URLSearchParams('target_type=session&target_id=sess-abc');
    const parsed = parseFilters(params, AuditFilterSchema, auditFilterDefaults);

    expect(parsed.target_type).toBe('session');
    expect(parsed.target_id).toBe('sess-abc');
  });

  it('parses a correlation_id-only deep link', () => {
    const params = new URLSearchParams('correlation_id=req-789');
    const parsed = parseFilters(params, AuditFilterSchema, auditFilterDefaults);

    expect(parsed.correlation_id).toBe('req-789');
  });
});

describe('validateRange', () => {
  it('accepts a custom range of exactly 7 days', () => {
    const filter: AuditFilter = {
      ...auditFilterDefaults,
      range: 'custom',
      start: '2026-06-24T12:00:00.000Z',
      end: '2026-07-01T12:00:00.000Z',
    };

    const result = validateRange(filter);

    expect('error' in result).toBe(false);
    if (!('error' in result)) {
      expect(result.start).toBeTruthy();
      expect(result.end).toBeTruthy();
    }
  });

  it('rejects a custom range longer than 7 days with a clear message', () => {
    const filter: AuditFilter = {
      ...auditFilterDefaults,
      range: 'custom',
      start: '2026-06-01T00:00:00Z',
      end: '2026-07-01T00:00:00Z',
    };

    const result = validateRange(filter);

    expect(result).toEqual({ error: 'Time range cannot exceed 7 days' });
  });
});
