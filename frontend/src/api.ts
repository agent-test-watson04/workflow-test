export type Role = 'MANAGER' | 'STAFF'
export type User = { id: number; email: string; role: Role }
export type Shift = { id: number; starts_at: string; ends_at: string; role: string; rate_paise: number; status: 'OPEN' | 'PENDING' | 'APPROVED'; staff_id?: number }
export type Claim = { id: number; shift_id: number; staff_id: number; email: string; status: 'PENDING' | 'APPROVED' | 'REJECTED'; starts_at: string; ends_at: string; role: string }
export type Pay = { week: string; minutes: number; pay_paise: number }
export type Report = { week: string; staff: (Pay & { staff_id: number; email: string })[] }
export type Session = { token: string; user: User }

const messages: Record<string, string> = {
  shift_overlap: 'This staff member already has an approved shift at that time.',
  shift_taken: 'This shift has already been claimed. Refresh to see what is available.',
  weekly_limit: 'Approving this shift would exceed the 48-hour weekly limit.',
  shift_has_claims: 'Resolve or retain this shift’s active claims before editing or deleting it.',
  claim_decided: 'This claim has already been decided. Refresh the page.',
  invalid_credentials: 'Check your email and password and try again.',
  email_taken: 'This email is already registered.',
  invalid_shift: 'Check the shift times, role and hourly rate.',
  invalid_week: 'Choose a valid ISO week.',
  unauthorized: 'Your session has expired. Log in again.',
  forbidden: 'You do not have permission to do that.',
  not_found: 'This item is no longer available.',
}

export class ApiError extends Error {
  constructor(public code: string, public status: number) {
    super(messages[code] ?? 'Something went wrong. Please try again.')
    this.name = 'ApiError'
  }
}

export async function request<T>(path: string, token?: string, init: RequestInit = {}): Promise<T> {
  let response: Response
  try {
    response = await fetch(`/api${path}`, {
      ...init,
      headers: { ...(init.body ? { 'Content-Type': 'application/json' } : {}), ...(token ? { Authorization: `Bearer ${token}` } : {}), ...init.headers },
    })
  } catch {
    throw new Error('Cannot reach the server. Check your connection and try again.')
  }
  let data: unknown
  try { data = await response.json() } catch { throw new Error('The server returned an unexpected response.') }
  if (!response.ok) {
    const code = typeof data === 'object' && data !== null && 'error' in data && typeof data.error === 'string' ? data.error : 'server_error'
    throw new ApiError(code, response.status)
  }
  return data as T
}

export const api = {
  login: (email: string, password: string) => request<Session>('/auth/login', undefined, { method: 'POST', body: JSON.stringify({ email, password }) }),
  signup: (email: string, password: string) => request<Session>('/auth/signup', undefined, { method: 'POST', body: JSON.stringify({ email, password }) }),
  shifts: (token: string) => request<Shift[]>('/shifts', token),
  myShifts: (token: string) => request<Shift[]>('/my/shifts', token),
  createShift: (token: string, shift: Omit<Shift, 'id' | 'status' | 'staff_id'>) => request<Shift>('/shifts', token, { method: 'POST', body: JSON.stringify(shift) }),
  updateShift: (token: string, id: number, shift: Omit<Shift, 'id' | 'status' | 'staff_id'>) => request<Shift>(`/shifts/${id}`, token, { method: 'PUT', body: JSON.stringify(shift) }),
  deleteShift: (token: string, id: number) => request<{ deleted: boolean }>(`/shifts/${id}`, token, { method: 'DELETE' }),
  claim: (token: string, id: number) => request<{ id: number; status: string }>(`/shifts/${id}/claim`, token, { method: 'POST' }),
  claims: (token: string) => request<Claim[]>('/claims', token),
  decide: (token: string, id: number, decision: 'approve' | 'reject') => request<{ status: string }>(`/claims/${id}/${decision}`, token, { method: 'POST' }),
  pay: (token: string, week: string) => request<Pay>(`/my/pay?week=${encodeURIComponent(week)}`, token),
  report: (token: string, week: string) => request<Report>(`/reports/weekly?week=${encodeURIComponent(week)}`, token),
}
