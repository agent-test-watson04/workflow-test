import { beforeEach, describe, expect, it, vi } from 'vitest'

beforeEach(() => {
  const items = new Map<string, string>()
  vi.stubGlobal('sessionStorage', {
    getItem: (key: string) => items.get(key) ?? null,
    setItem: (key: string, value: string) => items.set(key, value),
    removeItem: (key: string) => items.delete(key),
  })
  vi.resetModules()
})

describe('FitDesk API client', () => {
  it('accepts an empty successful DELETE response', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true, status: 204 }))
    const { api } = await import('./api')
    await expect(api('/closed-days/1/', { method: 'DELETE' })).resolves.toBeUndefined()
  })
  it('keeps the bearer token with authenticated requests', async () => {
    const fetcher = vi.fn().mockResolvedValue({ ok: true, status: 200, json: async () => ({ id: 1 }) })
    vi.stubGlobal('fetch', fetcher)
    const { api, setToken } = await import('./api')
    setToken('test-token')
    await api('/me/')
    expect(fetcher.mock.calls[0][1].headers.Authorization).toBe('Bearer test-token')
  })
})
