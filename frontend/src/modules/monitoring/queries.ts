import { useQuery } from '@tanstack/vue-query'
import { monitoringApi } from './api'

const ALL = ['monitoring'] as const
const REFRESH_MS = 30_000

export const useUptimeBoard = () => useQuery({
  queryKey: [...ALL, 'board'],
  queryFn: async ({ signal }) => (await monitoringApi.board(signal)).data,
  refetchInterval: REFRESH_MS,
})

export const useCertificates = () => useQuery({
  queryKey: [...ALL, 'certificates'],
  queryFn: async ({ signal }) => (await monitoringApi.certificates(signal)).data.certificates ?? [],
  refetchInterval: REFRESH_MS,
})
