import { notifications } from '@mantine/notifications';
import type { ZodType } from 'zod';

import { ErrorEnvelopeSchema } from '../../features/sessions/api/schemas';
import { ApiError, HttpError, ValidationError } from './errors';

export async function apiMutate<T>(
  url: string,
  init: { method: 'POST' | 'DELETE'; body?: unknown },
  schema?: ZodType<T>,
): Promise<T | void> {
  const { method, body } = init;

  const res = await fetch(url, {
    method,
    headers: body !== undefined ? { 'Content-Type': 'application/json' } : undefined,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });

  if (!res.ok) {
    let raw: unknown;

    try {
      raw = await res.json();
    } catch {
      throw new HttpError(res.status, url);
    }

    const envelope = ErrorEnvelopeSchema.safeParse(raw);

    if (envelope.success) {
      throw new ApiError(
        res.status,
        envelope.data.error,
        envelope.data.message,
        envelope.data.details,
      );
    }

    throw new HttpError(res.status, url);
  }

  if (!schema) {
    return;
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
