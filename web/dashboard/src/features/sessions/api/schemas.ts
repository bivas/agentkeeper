import { z } from 'zod';

export const SessionStatusSchema = z.enum(['active', 'expired', 'revoked']);
export type SessionStatus = z.infer<typeof SessionStatusSchema>;

export const ClientSessionGroupSchema = z.object({
  clientId: z.string(),
  clientName: z.string(),
  sessionCount: z.number().int().min(1),
  earliestCreatedAt: z.string(),
  latestExpiresAt: z.string(),
  latestActivityAt: z.string(),
  latestRotationAt: z.string(),
});

export type ClientSessionGroup = z.infer<typeof ClientSessionGroupSchema>;

export const GroupedSessionsPageSchema = z.object({
  groups: z.array(ClientSessionGroupSchema),
  nextCursor: z.string(),
});

export type GroupedSessionsPage = z.infer<typeof GroupedSessionsPageSchema>;

export const SessionItemSchema = z.object({
  sessionId: z.string(),
  clientId: z.string(),
  status: SessionStatusSchema,
  createdAt: z.string(),
  expiresAt: z.string(),
  lastActivityAt: z.string(),
  apiKeyPrefix: z.string().nullish(),
  revokedAt: z.string().nullable().optional(),
});

export type SessionItem = z.infer<typeof SessionItemSchema>;

export const ClientSessionsPageSchema = z.object({
  sessions: z.array(SessionItemSchema),
  nextCursor: z.string(),
});

export type ClientSessionsPage = z.infer<typeof ClientSessionsPageSchema>;

export const RevokeSessionResultSchema = z.object({
  sessionId: z.string(),
  status: z.literal('revoked'),
});

export type RevokeSessionResult = z.infer<typeof RevokeSessionResultSchema>;

export const RevokeAllResultSchema = z.object({
  clientId: z.string(),
  revokedCount: z.number().int(),
});

export type RevokeAllResult = z.infer<typeof RevokeAllResultSchema>;

const ErrorDetailSchema = z.object({
  field: z.string().optional(),
  message: z.string(),
});

export const ErrorEnvelopeSchema = z.object({
  error: z.string(),
  message: z.string(),
  details: z.array(ErrorDetailSchema).optional(),
});

export type ErrorEnvelope = z.infer<typeof ErrorEnvelopeSchema>;
