import { z } from 'zod';

export const ClientSummary = z.object({
  id: z.string().uuid(),
  displayName: z.string(),
  status: z.enum(['active', 'suspended', 'deleted']),
  createdAt: z.string(),
  updatedAt: z.string(),
});

export type ClientSummary = z.infer<typeof ClientSummary>;

export const ClientList = z.object({
  clients: z.array(ClientSummary),
  nextCursor: z.string(),
});

export type ClientList = z.infer<typeof ClientList>;

export const ErrorEnvelope = z.object({
  error: z.string(),
  message: z.string(),
  details: z.array(z.unknown()).optional(),
});

export type ErrorEnvelope = z.infer<typeof ErrorEnvelope>;
