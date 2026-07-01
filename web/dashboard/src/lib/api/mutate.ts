import { notifications } from '@mantine/notifications';
import type { ZodType } from 'zod';

import { ErrorEnvelope } from '../../features/users/schemas';
import { HttpError, ValidationError } from './errors';

type ApiMutateOptions<T> = {
  method: 'POST' | 'DELETE';
  body?: unknown;
  schema?: ZodType<T>;
  sensitive?: boolean;
};

export async function apiMutate<T = void>(
  url: string,
  options: ApiMutateOptions<T>,
): Promise<T> {
  const { method, body, schema, sensitive } = options;

  const init: RequestInit = { method };
  if (body !== undefined) {
    init.headers = { 'Content-Type': 'application/json' };
    init.body = JSON.stringify(body);
  }

  const res = await fetch(url, init);

  if (!res.ok) {
    let raw: unknown;
    try {
      raw = await res.json();
    } catch {
      throw new HttpError(res.status, url);
    }

    const envelope = ErrorEnvelope.safeParse(raw);
    if (envelope.success) {
      throw new HttpError(res.status, url, envelope.data.message, envelope.data.error);
    }

    throw new HttpError(res.status, url);
  }

  if (res.status === 204 || !schema) {
    return undefined as T;
  }

  const raw = await res.json();
  const result = schema.safeParse(raw);

  if (!result.success) {
    if (sensitive === true) {
      console.error(`Response failed validation for ${url} (sensitive payload redacted)`);
    } else {
      console.error(raw, result.error.issues);
    }

    throw new ValidationError(
      `Response failed validation for ${url}`,
      url,
      result.error.issues,
      raw,
    );
  }

  return result.data;
}

type RunMutationConfig<T> = {
  action: string;
  run: () => Promise<T>;
  revalidate?: () => Promise<unknown>;
  successMessage?: string | ((result: T) => string);
  onSuccess?: (result: T) => void;
};

export async function runMutation<T>(
  config: RunMutationConfig<T>,
): Promise<{ ok: true; result: T } | { ok: false; error: unknown }> {
  const { action, run, revalidate, successMessage, onSuccess } = config;

  try {
    const result = await run();
    const message =
      typeof successMessage === 'function' ? successMessage(result) : successMessage;

    notifications.show({
      message: message ?? `Successfully ${action}`,
      color: 'green',
    });

    await revalidate?.();
    onSuccess?.(result);

    return { ok: true, result };
  } catch (error) {
    const message =
      error instanceof HttpError && error.message
        ? error.message
        : `Failed to ${action}`;

    notifications.show({
      message,
      color: 'red',
    });

    return { ok: false, error };
  }
}
