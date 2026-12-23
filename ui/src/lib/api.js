// Pembungkus fetch untuk /api/v1. Cookie sesi (HttpOnly) dikirim otomatis.
import { tr, trs } from './i18n.js'
export class ApiError extends Error {
  constructor(status, message) {
    super(message)
    this.status = status
  }
}

export async function api(method, path, body) {
  const res = await fetch('/api/v1' + path, {
    method,
    headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
    credentials: 'same-origin',
  })
  let data = null
  try {
    data = await res.json()
  } catch {}
  if (!res.ok) throw new ApiError(res.status, trs(data?.error) || tr('Permintaan gagal ({status})', { status: res.status }))
  return data
}

export const get = (p) => api('GET', p)
export const post = (p, b) => api('POST', p, b ?? {})
