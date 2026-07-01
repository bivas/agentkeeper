import { z } from 'zod';

export const ErrorEnvelope = z.object({
  error: z.string(),
  message: z.string(),
  details: z.array(z.unknown()).optional(),
});

export type ErrorEnvelope = z.infer<typeof ErrorEnvelope>;
