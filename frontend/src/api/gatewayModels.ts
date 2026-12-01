export interface GatewayModelListResult {
  modelIds: string[]
  responseBytes: number
}

function normalizeModelsUrl(baseUrl: string): string {
  const fallback = typeof window !== 'undefined' ? window.location.origin : ''
  const value = (baseUrl || fallback).trim().replace(/\/+$/, '')
  if (!value) return '/v1/models'
  return /\/v1$/i.test(value) ? `${value}/models` : `${value}/v1/models`
}

function modelIdFromItem(item: unknown): string {
  if (typeof item === 'string') return item
  if (!item || typeof item !== 'object') return ''
  const record = item as Record<string, unknown>
  for (const key of ['id', 'slug', 'name']) {
    const value = record[key]
    if (typeof value === 'string' && value.trim()) return value
  }
  return ''
}

function collectModelIds(payload: unknown): string[] {
  const list = Array.isArray(payload)
    ? payload
    : payload && typeof payload === 'object'
      ? (() => {
          const record = payload as Record<string, unknown>
          if (Array.isArray(record.data)) return record.data
          if (Array.isArray(record.models)) return record.models
          return []
        })()
      : []

  const seen = new Set<string>()
  const ids: string[] = []
  for (const item of list) {
    const raw = modelIdFromItem(item).trim()
    if (!raw) continue
    // Gemini-style entries carry a "models/" prefix that chat clients do not use.
    const id = raw.replace(/^models\//, '')
    if (!id || seen.has(id)) continue
    seen.add(id)
    ids.push(id)
  }
  return ids
}

/** Lists the models this API key can actually use, straight from the gateway. */
export async function fetchGatewayModelIds(
  baseUrl: string,
  apiKey: string,
  signal?: AbortSignal
): Promise<GatewayModelListResult> {
  const response = await fetch(normalizeModelsUrl(baseUrl), {
    method: 'GET',
    headers: {
      Accept: 'application/json',
      Authorization: `Bearer ${apiKey}`
    },
    cache: 'no-store',
    signal
  })

  if (!response.ok) {
    throw new Error(`Models request failed with status ${response.status}`)
  }

  const text = await response.text()
  const payload: unknown = JSON.parse(text)
  return {
    modelIds: collectModelIds(payload),
    responseBytes: new TextEncoder().encode(text).byteLength
  }
}
