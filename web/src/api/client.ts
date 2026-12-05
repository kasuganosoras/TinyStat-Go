import type {
  BootstrapData,
  IncidentsCalendarResponse,
  IncidentsResponse,
  LogsResponse,
  ServiceDetail,
  ServiceFormPayload,
  UserInfo,
} from '../types'

let csrfToken = ''

export function setCSRFToken(token: string) {
  csrfToken = token || ''
}

async function request<T>(url: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers || {})
  if (options.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }
  if (csrfToken && options.method && options.method !== 'GET') {
    headers.set('X-CSRF-Token', csrfToken)
  }

  const res = await fetch(url, {
    ...options,
    headers,
    credentials: 'same-origin',
  })

  const data = await res.json().catch(() => ({ code: res.status, message: res.statusText }))
  if (!res.ok || (typeof data.code === 'number' && data.code !== 200)) {
    throw new Error(data.message || `Request failed (${res.status})`)
  }
  return data as T
}

export const api = {
  bootstrap: () => request<BootstrapData>('/api/bootstrap'),
  getLogs: () => request<LogsResponse>('/api/logs'),
  getIncidents: (page = 1, filter: 'events' | 'all' = 'events') =>
    request<IncidentsResponse>(`/api/incidents?page=${page}&filter=${filter}`),
  getIncidentsCalendar: (offset = 0) =>
    request<IncidentsCalendarResponse>(`/api/incidents/calendar?offset=${offset}`),
  getIncident: (date: string) =>
    request<{ code: number; incident: string }>(`/api/incident?date=${encodeURIComponent(date)}`),
  editIncident: (date: string, incident: string) =>
    request<{ code: number }>('/api/incident', {
      method: 'POST',
      body: JSON.stringify({ date, incident }),
    }),
  getBroadcast: () => request<{ code: number; broadcast: string }>('/api/broadcast'),
  editBroadcast: (broadcast: string) =>
    request<{ code: number; status_description_html: string }>('/api/broadcast', {
      method: 'POST',
      body: JSON.stringify({ broadcast }),
    }),
  editConfig: (name: string, data: string) =>
    request<{ code: number }>('/api/config', {
      method: 'POST',
      body: JSON.stringify({ name, data }),
    }),
  getService: (id: number) =>
    request<{ code: number; service: ServiceDetail }>(`/api/service?id=${id}`),
  createService: (payload: ServiceFormPayload) =>
    request<{ code: number; message: string }>('/api/service', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  editService: (payload: ServiceFormPayload) =>
    request<{ code: number; message: string }>('/api/service', {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  deleteService: (id: number) =>
    request<{ code: number; message: string }>('/api/service', {
      method: 'DELETE',
      body: JSON.stringify({ id }),
    }),
  sortService: (ids: number[]) =>
    request<{ code: number }>('/api/service/sort', {
      method: 'POST',
      body: JSON.stringify({ ids }),
    }),
  login: (username: string, password: string) =>
    request<{ code: number; csrf_token: string; user: UserInfo }>('/api/login', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    }),
  logout: () =>
    request<{ code: number }>('/api/logout', {
      method: 'POST',
      body: JSON.stringify({}),
    }),
  subscribe: (email: string, services: number[]) =>
    request<{ code: number; message: string }>('/api/subscribe', {
      method: 'POST',
      body: JSON.stringify({ email, services }),
    }),
}
