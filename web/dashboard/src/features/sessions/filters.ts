import { z } from 'zod';

import { SessionStatusSchema } from './api/schemas';

export const FilterStateSchema = z.object({
  view: z.enum(['active', 'recent24h']),
  client_id: z.string(),
  status: z.preprocess(
    (value) => {
      if (value === undefined || value === null) {
        return [];
      }
      return Array.isArray(value) ? value : [value];
    },
    z.array(SessionStatusSchema),
  ),
});

export type FilterState = z.infer<typeof FilterStateSchema>;

export const defaults: FilterState = {
  view: 'active',
  client_id: '',
  status: [],
};
