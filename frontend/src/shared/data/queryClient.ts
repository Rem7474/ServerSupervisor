import { QueryClient } from '@tanstack/vue-query'

/**
 * The one copy of the data read from the server. A module reads and writes it
 * through its queries.ts: screens asking for the same key share one request, and
 * an answer younger than `staleTime` is not asked for again.
 *
 * It lives in memory: signing out reloads the page, which empties it.
 */
export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      // A failure is shown at once; the user, or the next refresh, tries again.
      retry: false,
      // "Offline" for the browser does not mean the server is out of reach on a
      // local network, and the service worker answers when it is.
      networkMode: 'always',
    },
    mutations: { networkMode: 'always' },
  },
})
