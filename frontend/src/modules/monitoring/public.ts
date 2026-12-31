import { computed } from 'vue'
import { useUptimeBoard } from './queries'

/** When the ongoing outage of each probe that is down began, by probe id. */
export function useDownSince() {
  const board = useUptimeBoard()
  return computed<Record<string, string>>(() => {
    const out: Record<string, string> = {}
    for (const { probe, down_since } of board.data.value?.probes ?? []) {
      if (down_since) out[probe.id] = down_since
    }
    return out
  })
}
