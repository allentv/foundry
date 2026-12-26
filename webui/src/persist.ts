// Page-session memory for screen state that must survive navigation
// (F43 draft, F103 report cache, F117 check results): module-level data
// outlives component unmounts, so switching tabs and coming back costs
// nothing. It resets on reload — a fresh visit starts clean, with no
// storage quota or serialization error paths.
const store = new Map<string, unknown>()

export function keep<T>(key: string, value: T): void {
  store.set(key, value)
}

export function recall<T>(key: string): T | undefined {
  return store.get(key) as T | undefined
}

export function forget(key?: string): void {
  if (key === undefined) {
    store.clear()
  } else {
    store.delete(key)
  }
}
