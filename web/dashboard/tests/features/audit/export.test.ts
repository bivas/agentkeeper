import { notifications } from '@mantine/notifications';
import dayjs from 'dayjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { buildExportUrl } from '../../../src/features/audit/api';
import { auditFilterDefaults } from '../../../src/features/audit/filters';
import { triggerExport } from '../../../src/features/audit/export';
import type { AuditFilter } from '../../../src/features/audit/schemas';

const FILTERED: AuditFilter = {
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
  range: '24h',
  start: '',
  end: '',
};

function parseExportUrl(href: string): URL {
  return new URL(href, 'http://localhost');
}

describe('audit export', () => {
  let createdAnchor: HTMLAnchorElement | undefined;
  let clickSpy: ReturnType<typeof vi.fn<() => void>>;

  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-07-01T14:30:45.123Z'));
    clickSpy = vi.fn<() => void>();
    createdAnchor = undefined;

    const originalCreateElement = Document.prototype.createElement;
    vi.spyOn(document, 'createElement').mockImplementation(function (
      this: Document,
      tagName: string,
      options?: ElementCreationOptions,
    ) {
      const el = originalCreateElement.call(this, tagName, options);
      if (tagName.toLowerCase() === 'a') {
        createdAnchor = el as HTMLAnchorElement;
        // `click` is typed as `() => void`; delegate to `clickSpy` so call
        // assertions below keep working without a direct-assignment type mismatch.
        vi.spyOn(createdAnchor, 'click').mockImplementation(() => clickSpy());
      }
      return el;
    });

    vi.spyOn(document.body, 'appendChild').mockImplementation((node) => node);
    vi.spyOn(document.body, 'removeChild').mockImplementation((node) => node);
    vi.stubGlobal('fetch', vi.fn());
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    notifications.clean();
  });

  it('buildExportUrl includes format, resolved range, and non-empty field filters only', () => {
    const url = buildExportUrl(FILTERED, 'csv');
    expect(url).toBeTruthy();

    const parsed = parseExportUrl(url!);
    expect(parsed.pathname).toBe('/api/audit/events/export');
    expect(parsed.searchParams.get('format')).toBe('csv');
    expect(parsed.searchParams.get('start')).toBeTruthy();
    expect(parsed.searchParams.get('end')).toBeTruthy();
    expect(parsed.searchParams.get('actor_type')).toBe('agent');
    expect(parsed.searchParams.get('action')).toBe('secret.read');
    expect(parsed.searchParams.has('page_size')).toBe(false);
    expect(parsed.searchParams.has('cursor')).toBe(false);
    expect(parsed.searchParams.has('after_id')).toBe(false);
  });

  it('triggerExport(csv) navigates via a transient anchor with the expected filename', () => {
    const expectedTimestamp = dayjs().format('YYYYMMDD-HHmmss');
    triggerExport(FILTERED, 'csv');

    expect(createdAnchor).toBeDefined();
    expect(createdAnchor!.download).toBe(`audit-${expectedTimestamp}-csv.csv`);

    const parsed = parseExportUrl(createdAnchor!.href);
    expect(parsed.pathname).toBe('/api/audit/events/export');
    expect(parsed.searchParams.get('format')).toBe('csv');
    expect(parsed.searchParams.get('actor_type')).toBe('agent');
    expect(clickSpy).toHaveBeenCalledOnce();
    expect(fetch).not.toHaveBeenCalled();
  });

  it('triggerExport(jsonl) navigates via a transient anchor with the expected filename', () => {
    const expectedTimestamp = dayjs().format('YYYYMMDD-HHmmss');
    triggerExport(FILTERED, 'jsonl');

    expect(createdAnchor).toBeDefined();
    expect(createdAnchor!.download).toBe(`audit-${expectedTimestamp}-jsonl.jsonl`);

    const parsed = parseExportUrl(createdAnchor!.href);
    expect(parsed.pathname).toBe('/api/audit/events/export');
    expect(parsed.searchParams.get('format')).toBe('jsonl');
    expect(clickSpy).toHaveBeenCalledOnce();
    expect(fetch).not.toHaveBeenCalled();
  });

  it('blocks export when the range exceeds 7 days with a notification and no anchor', () => {
    const showSpy = vi.spyOn(notifications, 'show');
    const invalidFilter: AuditFilter = {
      ...auditFilterDefaults,
      range: 'custom',
      start: '2026-06-01T00:00:00Z',
      end: '2026-07-01T00:00:00Z',
    };

    triggerExport(invalidFilter, 'csv');

    expect(showSpy).toHaveBeenCalledWith(
      expect.objectContaining({
        color: 'red',
        message: 'Time range cannot exceed 7 days',
      }),
    );
    expect(createdAnchor).toBeUndefined();
    expect(clickSpy).not.toHaveBeenCalled();
    expect(fetch).not.toHaveBeenCalled();
  });
});
