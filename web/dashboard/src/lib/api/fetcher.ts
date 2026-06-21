import { notifications } from '@mantine/notifications';
import type { ZodSchema } from 'zod';

import { HttpError, ValidationError } from './errors';

export async function fetcher<T>(url: string, schema: ZodSchema<T>): Promise<T> {
  const res = await fetch(url);

  if (!res.ok) {
    throw new HttpError(res.status, url);
  }

  const raw = await res.json();
  const result = schema.safeParse(raw);

  if (!result.success) {
    notifications.show({
      title: 'Validation Error',
      message: `Response failed validation for ${url}`,
      color: 'red',
    });
    console.error(raw, result.error.issues);
    throw new ValidationError(
      `Response failed validation for ${url}`,
      url,
      result.error.issues,
      raw,
    );
  }

  return result.data;
}
