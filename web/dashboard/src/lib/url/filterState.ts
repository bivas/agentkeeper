import { useCallback, useMemo } from 'react';
import { useSearchParams } from 'react-router-dom';
import { z, type ZodType } from 'zod';

function serializeValue(value: unknown): string | string[] | null {
  if (value === null || value === undefined || value === '') {
    return null;
  }

  if (Array.isArray(value)) {
    if (value.length === 0) {
      return null;
    }
    return value.map(String);
  }

  if (typeof value === 'boolean') {
    return value ? 'true' : 'false';
  }

  return String(value);
}

function valuesEqual(a: unknown, b: unknown): boolean {
  if (Array.isArray(a) && Array.isArray(b)) {
    return a.length === b.length && a.every((item, index) => item === b[index]);
  }

  return a === b;
}

export function serializeFilters<T extends Record<string, unknown>>(
  filters: T,
  defaults: T,
): URLSearchParams {
  const params = new URLSearchParams();

  for (const key of Object.keys(defaults) as Array<keyof T & string>) {
    const value = filters[key];
    const defaultValue = defaults[key];

    if (valuesEqual(value, defaultValue)) {
      continue;
    }

    const serialized = serializeValue(value);
    if (serialized === null) {
      continue;
    }

    if (Array.isArray(serialized)) {
      for (const item of serialized) {
        params.append(key, item);
      }
      continue;
    }

    params.set(key, serialized);
  }

  return params;
}

export function parseFilters<T extends Record<string, unknown>>(
  params: URLSearchParams,
  schema: ZodType<T>,
  defaults: T,
): T {
  const input: Record<string, unknown> = { ...defaults };

  if (!(schema instanceof z.ZodObject)) {
    const result = schema.safeParse(input);
    return result.success ? result.data : defaults;
  }

  const shape = schema.shape;

  for (const key of Object.keys(shape)) {
    if (!params.has(key)) {
      continue;
    }

    const fieldSchema = shape[key];
    const values = params.getAll(key);
    const rawValue = values.length > 1 ? values : values[0];
    const parsed = fieldSchema.safeParse(rawValue);

    if (parsed.success) {
      input[key] = parsed.data;
    }
  }

  return input as T;
}

export function useFilterState<T extends Record<string, unknown>>(
  schema: ZodType<T>,
  defaults: T,
): [T, (next: Partial<T>) => void] {
  const [searchParams, setSearchParams] = useSearchParams();

  const filters = useMemo(
    () => parseFilters(searchParams, schema, defaults),
    [searchParams, schema, defaults],
  );

  const setFilters = useCallback(
    (next: Partial<T>) => {
      const merged = { ...filters, ...next };
      setSearchParams(serializeFilters(merged, defaults), { replace: true });
    },
    [filters, defaults, setSearchParams],
  );

  return [filters, setFilters];
}
