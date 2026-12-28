export interface Container {
  id: string
  name: string
  hostname?: string
  host_id: string
  image: string
  image_tag?: string
  image_digest?: string
  state: string
  labels?: Record<string, string>
  env_vars?: Record<string, string>
  volumes?: string[]
  networks?: string[]
  net_rx_bytes?: number
  net_tx_bytes?: number
  ports?: string
}

export interface VersionComparison {
  tracker_id?: string
  host_id?: string
  docker_image: string
  image_tag?: string
  image_digest?: string
  running_version?: string
  latest_version?: string
  status?: string
  is_up_to_date?: boolean
  update_confirmed?: boolean
  running_built_at?: string | null
  latest_built_at?: string | null
  unknown_reason?: string
}
