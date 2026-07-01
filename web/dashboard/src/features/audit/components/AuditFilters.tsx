import { Select, SimpleGrid, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { type ComponentType, useEffect, useState } from 'react';

import type { AuditFilter, RangePreset } from '../schemas';

const RANGE_OPTIONS: { value: RangePreset; label: string }[] = [
  { value: '1h', label: 'Last 1 hour' },
  { value: '6h', label: 'Last 6 hours' },
  { value: '24h', label: 'Last 24 hours' },
  { value: '7d', label: 'Last 7 days' },
  { value: 'custom', label: 'Custom range' },
];

const TEXT_FILTERS: { key: keyof AuditFilter; label: string }[] = [
  { key: 'actor_type', label: 'Actor type' },
  { key: 'actor_id', label: 'Actor ID' },
  { key: 'actor_name', label: 'Actor name' },
  { key: 'action', label: 'Action' },
  { key: 'target_type', label: 'Target type' },
  { key: 'target_id', label: 'Target ID' },
  { key: 'target_name', label: 'Target name' },
  { key: 'result_status', label: 'Result status' },
  { key: 'correlation_id', label: 'Correlation ID' },
  { key: 'source_service', label: 'Source service' },
];

function CustomRangePickers({
  filters,
  onChange,
}: {
  filters: AuditFilter;
  onChange(next: AuditFilter): void;
}) {
  const [DateTimePicker, setDateTimePicker] = useState<ComponentType<{
    label: string;
    value: Date | null;
    onChange(value: string | null): void;
  }> | null>(null);
  const [loadError, setLoadError] = useState(false);

  useEffect(() => {
    let active = true;

    import('@mantine/dates')
      .then((module) => {
        if (active) {
          setDateTimePicker(() => module.DateTimePicker);
        }
      })
      .catch((error: unknown) => {
        if (!active) {
          return;
        }
        console.error('Failed to load the custom date range picker', error);
        setLoadError(true);
        notifications.show({
          title: 'Custom range unavailable',
          message: 'Failed to load the date picker. Try refreshing the page.',
          color: 'red',
        });
      });

    return () => {
      active = false;
    };
  }, []);

  const update = (partial: Partial<AuditFilter>) => {
    onChange({ ...filters, ...partial });
  };

  if (!DateTimePicker) {
    const fallbackError = loadError ? 'Date picker failed to load' : undefined;
    return (
      <>
        <TextInput label="Start" value={filters.start} readOnly error={fallbackError} />
        <TextInput label="End" value={filters.end} readOnly error={fallbackError} />
      </>
    );
  }

  return (
    <>
      <DateTimePicker
        label="Start"
        value={filters.start ? new Date(filters.start) : null}
        onChange={(value) => update({ start: value ? new Date(value).toISOString() : '' })}
      />
      <DateTimePicker
        label="End"
        value={filters.end ? new Date(filters.end) : null}
        onChange={(value) => update({ end: value ? new Date(value).toISOString() : '' })}
      />
    </>
  );
}

export function AuditFilters({
  filters,
  onChange,
}: {
  filters: AuditFilter;
  onChange(next: AuditFilter): void;
}) {
  const update = (partial: Partial<AuditFilter>) => {
    onChange({ ...filters, ...partial });
  };

  return (
    <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }} spacing="sm">
      <Select
        label="Time range"
        data={RANGE_OPTIONS}
        value={filters.range}
        onChange={(value) => update({ range: (value as RangePreset) ?? '24h' })}
      />
      {filters.range === 'custom' ? (
        <CustomRangePickers filters={filters} onChange={onChange} />
      ) : null}
      {TEXT_FILTERS.map(({ key, label }) => (
        <TextInput
          key={key}
          label={label}
          value={filters[key]}
          onChange={(event) => update({ [key]: event.currentTarget.value })}
        />
      ))}
    </SimpleGrid>
  );
}
