import { z } from 'zod';

export const ClientStatus = z.enum(['active', 'suspended', 'deleted']);

export const ClientListFilterSchema = z.object({
  name: z.string(),
  status: z.preprocess(
    (value) => {
      if (value === undefined || value === null || value === '') {
        return [];
      }

      return Array.isArray(value) ? value : [value];
    },
    z.array(ClientStatus),
  ),
});

export type ClientListFilters = z.infer<typeof ClientListFilterSchema>;

export const clientListFilterDefaults: ClientListFilters = {
  name: '',
  status: [],
};
