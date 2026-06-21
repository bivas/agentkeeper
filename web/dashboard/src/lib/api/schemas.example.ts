import { z } from 'zod';

export const HealthSchema = z.object({
  status: z.string(),
});

export type Health = z.infer<typeof HealthSchema>;

export const ExampleItemSchema = z.object({
  id: z.string(),
  name: z.string(),
  tags: z.array(z.string()),
  metadata: z.object({
    createdAt: z.string(),
    active: z.boolean(),
  }),
});

export type ExampleItem = z.infer<typeof ExampleItemSchema>;
