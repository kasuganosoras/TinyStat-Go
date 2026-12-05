export interface UserInfo {
  id: number
  username: string
}

export interface BootstrapData {
  code: number
  site_title: string
  site_description: string
  status_description_html: string
  theme: 'light' | 'dark'
  locale: string
  messages: Record<string, string>
  user: UserInfo | null
  csrf_token: string
}

export interface StatusIncident {
  start: number
  end: number | null
  status: 'normal' | 'warning' | 'error'
  reason?: string
}

export interface DayStatus {
  date: string
  status: 'normal' | 'warning' | 'error' | 'unknown'
  incident: StatusIncident[]
}

export interface ServiceLog {
  id: number
  name: string
  description: string
  sort: number
  data: DayStatus[]
}

export interface LogsResponse {
  code: number
  today: string
  now_unix: number
  services: ServiceLog[]
}

export interface AutoIncident {
  service_id: number
  service_name: string
  date: string
  start: number
  end: number | null
  status: 'warning' | 'error'
  reason: string
}

export interface IncidentItem {
  date: string
  html: string
  auto_incidents: AutoIncident[]
}

export interface IncidentsResponse {
  code: number
  page: number
  pages: number
  filter: 'events' | 'all'
  date: string
  items: IncidentItem[]
}

export interface IncidentsCalendarResponse {
  code: number
  today: string
  now_unix: number
  offset: number
  can_prev: boolean
  start_month: string
  end_month: string
  has_data_dates: Record<string, boolean>
  manual_html: Record<string, string>
  auto_incidents: Record<string, AutoIncident[]>
}

export interface ServiceExtra {
  ssl_verify: boolean
  method: string
  data: string
  headers: string[]
  hide_sensitive: boolean
}

export interface ServiceDetail {
  id: number
  name: string
  description: string
  type: 'http' | 'tcp' | 'udp' | 'icmp'
  host: string
  port: number
  status: number | null
  response: string
  extra: ServiceExtra
  sort: number
}

export interface ServiceFormPayload {
  id?: number
  name: string
  description: string
  type: 'http' | 'tcp' | 'udp' | 'icmp'
  host: string
  port: number
  status: number | null
  response: string
  ssl_verify: boolean
  method: string
  data: string
  headers: string
  hide_sensitive: boolean
}
