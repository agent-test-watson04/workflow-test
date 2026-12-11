import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, request } from './api'

afterEach(() => vi.unstubAllGlobals())
describe('API client', () => {
  it('sends bearer identity and JSON payloads to the proxy', async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => ({ id: 7 }) })
    vi.stubGlobal('fetch', fetchMock)
    await expect(request('/shifts', 'token', { method: 'POST', body: JSON.stringify({ role: 'Floor' }) })).resolves.toEqual({ id: 7 })
    expect(fetchMock).toHaveBeenCalledWith('/api/shifts', expect.objectContaining({ headers: expect.objectContaining({ Authorization: 'Bearer token', 'Content-Type': 'application/json' }) }))
  })
  it('turns scheduling conflicts into clear messages', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: false, status: 409, json: async () => ({ error: 'weekly_limit' }) }))
    await expect(request('/claims/3/approve', 'token')).rejects.toMatchObject({ code: 'weekly_limit', status: 409, message: expect.stringContaining('48-hour') })
  })
  it('handles network failures without leaking internals', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('network internal details')))
    await expect(request('/shifts')).rejects.toThrow('Cannot reach the server')
    expect(new ApiError('shift_taken', 409).message).toContain('already been claimed')
  })
})
