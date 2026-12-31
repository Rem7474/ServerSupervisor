export interface HttpErrorEvent {
  status: number | null
  message: string
  timestamp: number
}

type HttpErrorListener = (event: HttpErrorEvent) => void

const listeners = new Set<HttpErrorListener>()

export function subscribeHttpErrors(listener: HttpErrorListener): () => void {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

export function emitHttpError(status: number | null, message: string): void {
  const event: HttpErrorEvent = {
    status,
    message,
    timestamp: Date.now(),
  }

  for (const listener of listeners) {
    listener(event)
  }
}

// Connectivity recovery channel: emitted on any successful API response so the
// "server unreachable" banner can auto-clear once the backend answers again.
type NetworkOkListener = () => void
const networkOkListeners = new Set<NetworkOkListener>()

export function subscribeNetworkOk(listener: NetworkOkListener): () => void {
  networkOkListeners.add(listener)
  return () => {
    networkOkListeners.delete(listener)
  }
}

export function emitNetworkOk(): void {
  for (const listener of networkOkListeners) {
    listener()
  }
}
// The service worker answered from its copy: `at` is when the server gave it,
// null when that is unknown.
type CachedDataListener = (at: Date | null) => void
const cachedDataListeners = new Set<CachedDataListener>()

export function subscribeCachedData(listener: CachedDataListener): () => void {
  cachedDataListeners.add(listener)
  return () => {
    cachedDataListeners.delete(listener)
  }
}

export function emitCachedData(at: Date | null): void {
  for (const listener of cachedDataListeners) {
    listener(at)
  }
}
