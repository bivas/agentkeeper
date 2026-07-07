import { z } from 'zod';

export const AuditActorSchema = z.object({
  id: z.string(),
  type: z.string(),
  // Backend `pkg/audit.Actor.Name` is `json:"name,omitempty"` — only
  // operator-attributed actions carry a friendly name. System/client actors
  // (e.g. MCP secret-broker events) legitimately omit it.
  name: z.string().optional(),
  roles: z.array(z.string()).optional(),
});

export const AuditTargetSchema = z
  .object({
    id: z.string(),
    type: z.string(),
    name: z.string(),
  })
  .partial()
  .optional();

export const AuditResultSchema = z.object({
  status: z.string(),
  reason: z.string().optional(),
});

export const AuditSourceSchema = z.object({
  service: z.string(),
  instance: z.string().optional(),
});

export const AuditEventSchema = z.object({
  id: z.string(),
  timestamp: z.string(),
  schemaVersion: z.string(),
  action: z.string(),
  actor: AuditActorSchema,
  target: AuditTargetSchema,
  result: AuditResultSchema,
  source: AuditSourceSchema,
  // Backend `pkg/audit.Event.CorrelationID` is `json:"correlationId,omitempty"`
  // — not every event (e.g. system-originated revocations) is part of a
  // correlated request chain.
  correlationId: z.string().optional(),
  metadata: z.record(z.string(), z.unknown()).optional(),
});

export type AuditEvent = z.infer<typeof AuditEventSchema>;

export const AuditEventsResponseSchema = z.object({
  items: z.array(AuditEventSchema),
  next_cursor: z.string(),
  elapsed_ms: z.number(),
});

export type AuditEventsResponse = z.infer<typeof AuditEventsResponseSchema>;

export const RangePresetSchema = z.enum(['1h', '6h', '24h', '7d', 'custom']);

export type RangePreset = z.infer<typeof RangePresetSchema>;

export const AuditFilterSchema = z.object({
  actor_type: z.string(),
  actor_id: z.string(),
  actor_name: z.string(),
  action: z.string(),
  target_type: z.string(),
  target_id: z.string(),
  target_name: z.string(),
  result_status: z.string(),
  correlation_id: z.string(),
  source_service: z.string(),
  range: RangePresetSchema,
  start: z.string(),
  end: z.string(),
});

export type AuditFilter = z.infer<typeof AuditFilterSchema>;

export const OperatorSchema = z.object({
  name: z.string(),
  email: z.string(),
});

export type Operator = z.infer<typeof OperatorSchema>;

export const SavedViewSchema = z.object({
  id: z.string(),
  name: z.string(),
  filters: AuditFilterSchema,
});

export type SavedView = z.infer<typeof SavedViewSchema>;
