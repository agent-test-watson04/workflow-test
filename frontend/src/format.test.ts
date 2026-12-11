import { describe, expect, it } from 'vitest'
import { dayKey, displayTime, fromISTInput, money, toISTInput, weekKey } from './format'
import { shiftPayload, validateLogin, validateShift } from './validation'

describe('IST and money formatting', () => {
  it('shows rupees and paise, including overtime example', () => {
    expect(money(1150000)).toContain('11,500.00')
    expect(money(150)).toContain('1.50')
  })
  it('converts IST shift form times to UTC without changing the instant', () => {
    expect(fromISTInput('2026-01-05T09:30')).toBe('2026-01-05T04:00:00.000Z')
    expect(toISTInput('2026-01-05T04:00:00Z')).toBe('2026-01-05T09:30')
    expect(dayKey('2026-01-04T19:30:00Z')).toBe('2026-01-05')
    expect(displayTime('2026-01-05T04:00:00Z')).toContain('9:30')
  })
  it('assigns a midnight-crossing Sunday shift to the starting ISO week', () => {
    expect(weekKey('2026-01-11T17:30:00Z')).toBe('2026-W02')
    expect(weekKey('2026-01-11T19:30:00Z')).toBe('2026-W03')
  })
})
describe('form validation', () => {
  const valid = { starts: '2026-01-05T09:00', ends: '2026-01-05T17:00', role: 'Floor', rate: '250.50' }
  it('rejects missing login fields', () => { expect(validateLogin('invalid', 'password123')).toContain('email');expect(validateLogin('a@b.test', 'short')).toContain('Password') })
  it('rejects backwards and excessive shifts and bad rates', () => {
    expect(validateShift({ ...valid, ends: '2026-01-05T08:00' })).toContain('End')
    expect(validateShift({ ...valid, ends: '2026-01-07T09:00' })).toContain('End')
    expect(validateShift({ ...valid, rate: '1.234' })).toContain('rate')
  })
  it('creates integer paise from validated input', () => {
    expect(validateShift(valid)).toBeNull()
    expect(shiftPayload(valid)).toMatchObject({ rate_paise: 25050, starts_at: '2026-01-05T03:30:00.000Z' })
  })
})
