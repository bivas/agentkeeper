import dayjs from 'dayjs';
import { notifications } from '@mantine/notifications';

import { buildExportUrl, type ExportFormat } from './api';
import { validateRange } from './filters';
import type { AuditFilter } from './schemas';

export function triggerExport(filters: AuditFilter, format: ExportFormat): void {
  const rangeResult = validateRange(filters);
  if ('error' in rangeResult) {
    notifications.show({
      title: 'Export blocked',
      message: rangeResult.error,
      color: 'red',
    });
    return;
  }

  const url = buildExportUrl(filters, format, rangeResult);
  if (!url) {
    return;
  }

  const ext = format === 'csv' ? 'csv' : 'jsonl';
  const timestamp = dayjs().format('YYYYMMDD-HHmmss');
  const filename = `audit-${timestamp}-${format}.${ext}`;

  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = filename;
  document.body.appendChild(anchor);
  anchor.click();
  document.body.removeChild(anchor);
}
