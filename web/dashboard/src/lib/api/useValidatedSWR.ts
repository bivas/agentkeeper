import useSWR, { type SWRConfiguration } from 'swr';
import type { ZodSchema } from 'zod';

import { fetcher } from './fetcher';

export function useValidatedSWR<T>(
  key: string | null,
  schema: ZodSchema<T>,
  options?: SWRConfiguration,
) {
  return useSWR(key, (url: string) => fetcher(url, schema), options);
}
