export type Role = 'admin' | 'trainer' | 'member'
export type User = { id: number; username: string; first_name: string; last_name: string; role: Role }
export type FitnessClass = { id: number; title: string; trainer: number; trainer_name: string; starts_at: string; ends_at: string; capacity: number; cancelled: boolean; booked_count: number; is_booked: boolean }
export type Booking = { id: number; fitness_class: FitnessClass; cancelled: boolean; created_at: string }
export type Schedule = { id: number; trainer: number; weekday: number; start_time: string; end_time: string }
export type ClosedDay = { id: number; date: string; reason: string }

const base = import.meta.env.VITE_API_BASE || '/api/v1'
let accessToken = sessionStorage.getItem('fitdesk_access')

export function setToken(token: string | null) {
  accessToken = token
  if (token) sessionStorage.setItem('fitdesk_access', token)
  else {
    sessionStorage.removeItem('fitdesk_access')
    sessionStorage.removeItem('fitdesk_refresh')
  }
}

export async function login(username: string, password: string) {
  const response = await fetch(`${base}/auth/token/`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ username, password }),
  })
  if (!response.ok) throw new Error('Sign in failed. Check your username and password.')
  const result: { access: string; refresh: string } = await response.json()
  setToken(result.access)
  sessionStorage.setItem('fitdesk_refresh', result.refresh)
}

export async function api<T>(path: string, options: RequestInit = {}, retry = true): Promise<T> {
  const response = await fetch(`${base}${path}`, {
    ...options,
    headers: { 'Content-Type': 'application/json', ...(accessToken ? { Authorization: `Bearer ${accessToken}` } : {}), ...options.headers },
  })
  if (response.status === 401 && retry && sessionStorage.getItem('fitdesk_refresh')) {
    const refreshed = await fetch(`${base}/auth/refresh/`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ refresh: sessionStorage.getItem('fitdesk_refresh') }) })
    if (refreshed.ok) {
      const data: { access: string } = await refreshed.json()
      setToken(data.access)
      return api<T>(path, options, false)
    }
    setToken(null)
  }
  if (!response.ok) {
    const detail: unknown = await response.json().catch(() => null)
    const message = detail && typeof detail === 'object' && 'detail' in detail ? String(detail.detail) :
      detail && typeof detail === 'object' ? Object.values(detail).flat().join(' ') : ''
    throw new Error(message || `Request failed (${response.status}). Please try again.`)
  }
  if (response.status === 204) return undefined as T
  return response.json() as Promise<T>
}
