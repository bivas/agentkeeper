const KEY_PREFIX = 'ak-';

function namespacedKey(key: string): string {
  return `${KEY_PREFIX}${key}`;
}

export function getPreference<T>(key: string, fallback: T): T {
  try {
    const raw = localStorage.getItem(namespacedKey(key));
    if (raw === null) {
      return fallback;
    }

    return JSON.parse(raw) as T;
  } catch {
    return fallback;
  }
}

export function setPreference<T>(key: string, value: T): void {
  try {
    localStorage.setItem(namespacedKey(key), JSON.stringify(value));
  } catch (error) {
    console.warn('Failed to persist preference', { key, error });
  }
}

export function removePreference(key: string): void {
  try {
    localStorage.removeItem(namespacedKey(key));
  } catch (error) {
    console.warn('Failed to remove preference', { key, error });
  }
}
