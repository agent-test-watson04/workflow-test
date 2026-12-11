import { fromISTInput } from './format'

export type ShiftForm = { starts: string; ends: string; role: string; rate: string }
export function validateShift(form: ShiftForm): string | null {
  if (!form.starts || !form.ends) return 'Choose both start and end times.'
  const start = Date.parse(`${form.starts}:00+05:30`)
  const end = Date.parse(`${form.ends}:00+05:30`)
  if (!Number.isFinite(start) || !Number.isFinite(end) || end <= start || end - start > 86400000) return 'End must be after start, within 24 hours.'
  if (!form.role.trim() || form.role.trim().length > 80) return 'Enter a role of up to 80 characters.'
  const rate = Number(form.rate)
  if (!/^\d+(\.\d{1,2})?$/.test(form.rate) || !Number.isFinite(rate) || rate <= 0 || rate > 100000) return 'Enter an hourly rate in rupees, with at most two decimals.'
  return null
}
export function shiftPayload(form: ShiftForm) {
  return { starts_at: fromISTInput(form.starts), ends_at: fromISTInput(form.ends), role: form.role.trim(), rate_paise: Math.round(Number(form.rate) * 100) }
}
export function validateLogin(email: string, password: string): string | null {
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim())) return 'Enter a valid email address.'
  if (password.length < 8) return 'Password must be at least 8 characters.'
  return null
}
