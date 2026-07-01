import { apiBasePath } from '../../../config/runtime';
import { useValidatedSWR } from '../../../lib/api/useValidatedSWR';
import { OperatorSchema } from '../schemas';

const ME_URL = `${apiBasePath}/me`;

export function useOperator() {
  const { data, error, isLoading } = useValidatedSWR(ME_URL, OperatorSchema);
  const operatorScope = data?.email || data?.name || 'anonymous';

  return { operator: data, operatorScope, error: error as Error | undefined, isLoading };
}
