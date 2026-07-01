import { z } from 'zod';

export const ClientSummary = z.object({
  id: z.string().uuid(),
  displayName: z.string(),
  status: z.enum(['active', 'suspended', 'deleted']),
  createdAt: z.string(),
  updatedAt: z.string(),
  activeSessionCount: z.number().int().nonnegative(),
  activeSessionCountCapped: z.boolean(),
});

export type ClientSummary = z.infer<typeof ClientSummary>;

export const ClientList = z.object({
  clients: z.array(ClientSummary),
  nextCursor: z.string(),
});

export type ClientList = z.infer<typeof ClientList>;

export const ClientCore = z.object({
  id: z.string().uuid(),
  displayName: z.string(),
  status: z.enum(['active', 'suspended', 'deleted']),
  metadata: z.record(z.string(), z.string()).optional().default({}),
  createdAt: z.string(),
  updatedAt: z.string(),
  deletedAt: z.string().optional(),
});

export type ClientCore = z.infer<typeof ClientCore>;

export const ClientCreated = ClientCore;

export type ClientCreated = z.infer<typeof ClientCreated>;

export const RoleRef = z.object({
  id: z.string().uuid(),
  name: z.string(),
  createdAt: z.string(),
});

export type RoleRef = z.infer<typeof RoleRef>;

export const RolesCatalog = z.object({
  roles: z.array(RoleRef),
});

export type RolesCatalog = z.infer<typeof RolesCatalog>;

export const RoleAssignment = z.object({
  clientId: z.string().uuid(),
  roleId: z.string().uuid(),
});

export type RoleAssignment = z.infer<typeof RoleAssignment>;

export const PathRule = z.object({
  id: z.string().uuid(),
  clientId: z.string().uuid(),
  pattern: z.string(),
  patternType: z.string(),
  effect: z.string(),
  createdAt: z.string(),
});

export type PathRule = z.infer<typeof PathRule>;

export const PathRuleCreated = PathRule;

export type PathRuleCreated = z.infer<typeof PathRuleCreated>;

export const ApiKeySummary = z.object({
  id: z.string().uuid(),
  clientId: z.string().uuid(),
  keyPrefix: z.string(),
  status: z.string(),
  createdAt: z.string(),
  expiresAt: z.string().nullable().optional(),
  lastValidatedAt: z.string().nullable().optional(),
});

export type ApiKeySummary = z.infer<typeof ApiKeySummary>;

export const ApiKeyCreated = z.object({
  id: z.string().uuid(),
  clientId: z.string().uuid(),
  key: z.string(),
  keyPrefix: z.string(),
  status: z.string(),
  createdAt: z.string(),
  expiresAt: z.string().nullable().optional(),
});

export type ApiKeyCreated = z.infer<typeof ApiKeyCreated>;

export const CredentialCreated = z.object({
  credentialId: z.string().uuid(),
  clientId: z.string().uuid(),
  secret: z.string(),
  createdAt: z.string(),
});

export type CredentialCreated = z.infer<typeof CredentialCreated>;

export const SessionsRevoked = z.object({
  clientId: z.string().uuid(),
  revokedCount: z.number().int().nonnegative(),
});

export type SessionsRevoked = z.infer<typeof SessionsRevoked>;

export const ClientDetail = z.object({
  client: ClientCore,
  roles: z.array(RoleRef),
  pathRules: z.array(PathRule),
  apiKeys: z.array(ApiKeySummary),
  activeSessionCount: z.number().int().nonnegative(),
  activeSessionCountCapped: z.boolean(),
});

export type ClientDetail = z.infer<typeof ClientDetail>;

export const ErrorEnvelope = z.object({
  error: z.string(),
  message: z.string(),
  details: z.array(z.unknown()).optional(),
});

export type ErrorEnvelope = z.infer<typeof ErrorEnvelope>;
