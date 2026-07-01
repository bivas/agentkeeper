import type { ZodIssue } from 'zod';

export class ValidationError extends Error {
  override readonly name = 'ValidationError';

  constructor(
    message: string,
    readonly url: string,
    readonly issues: ZodIssue[],
    readonly rawPayload: unknown,
  ) {
    super(message);
  }
}

export class HttpError extends Error {
  override readonly name = 'HttpError';

  constructor(
    readonly status: number,
    readonly url: string,
    message?: string,
    readonly code?: string,
  ) {
    super(message ?? `HTTP ${status} for ${url}`);
  }
}
