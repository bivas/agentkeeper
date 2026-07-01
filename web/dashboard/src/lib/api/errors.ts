import { z, type ZodIssue } from 'zod';

const ErrorDetailSchema = z.object({
  field: z.string().optional(),
  message: z.string(),
});

/** Platform error envelope shape shared by all API error responses (data-model §6). */
export const ErrorEnvelopeSchema = z.object({
  error: z.string(),
  message: z.string(),
  details: z.array(ErrorDetailSchema).optional(),
});

export type ErrorEnvelope = z.infer<typeof ErrorEnvelopeSchema>;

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

export class ApiError extends Error {
  override readonly name = 'ApiError';

  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly details?: { field?: string; message: string }[],
  ) {
    super(message);
  }
}
