import { useCallback, useEffect, useState } from 'react';

import { getPreference, setPreference } from '../../../lib/storage/preferences';
import type { AuditFilter, SavedView } from '../schemas';

const SAVED_VIEWS_KEY_PREFIX = 'audit-saved-views:';

export function savedViewsStorageKey(operatorScope: string): string {
  return `${SAVED_VIEWS_KEY_PREFIX}${operatorScope}`;
}

function duplicateNameMessage(name: string): string {
  return `A saved view named "${name}" already exists`;
}

export function useSavedViews(operatorScope: string) {
  const storageKey = savedViewsStorageKey(operatorScope);
  const [views, setViews] = useState<SavedView[]>(() => getPreference(storageKey, []));

  useEffect(() => {
    setViews(getPreference(storageKey, []));
  }, [storageKey]);

  const persist = useCallback(
    (next: SavedView[]) => {
      setPreference(storageKey, next);
      setViews(getPreference(storageKey, []));
    },
    [storageKey],
  );

  const save = useCallback(
    (name: string, filters: AuditFilter): { error?: string } => {
      const current = getPreference<SavedView[]>(storageKey, []);
      if (current.some((view) => view.name === name)) {
        return { error: duplicateNameMessage(name) };
      }

      const next: SavedView[] = [
        ...current,
        {
          id: crypto.randomUUID(),
          name,
          filters,
        },
      ];
      persist(next);
      return {};
    },
    [persist, storageKey],
  );

  const apply = useCallback(
    (id: string): AuditFilter | undefined => {
      const current = getPreference<SavedView[]>(storageKey, []);
      return current.find((view) => view.id === id)?.filters;
    },
    [storageKey],
  );

  const rename = useCallback(
    (id: string, name: string): { error?: string } => {
      const current = getPreference<SavedView[]>(storageKey, []);
      if (current.some((view) => view.name === name && view.id !== id)) {
        return { error: duplicateNameMessage(name) };
      }

      const next = current.map((view) => (view.id === id ? { ...view, name } : view));
      persist(next);
      return {};
    },
    [persist, storageKey],
  );

  const deleteView = useCallback(
    (id: string) => {
      const current = getPreference<SavedView[]>(storageKey, []);
      persist(current.filter((view) => view.id !== id));
    },
    [persist, storageKey],
  );

  return {
    views,
    save,
    apply,
    rename,
    delete: deleteView,
  };
}
