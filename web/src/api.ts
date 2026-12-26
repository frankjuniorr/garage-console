export type Quotas = { maxSize: number | null; maxObjects: number | null }
export type BucketSummary = {
  id: string; name: string; aliases: string[]; web: boolean; objects: number; bytes: number; quotas: Quotas; keys: number
}
export type Perms = { read: boolean; write: boolean; owner: boolean }
export type Bucket = BucketSummary & {
  indexDocument: string; errorDocument: string; siteUrl: string
  permissions: (Perms & { id: string; name: string })[]
  cors: unknown[]; lifecycle: unknown[]; expireDays: number | null; incompleteUploads: number
}
export type Folder = { name: string; prefix: string }
export type FileEntry = { name: string; key: string; size: number; modified: string }
export type Listing = { prefix: string; folders: Folder[]; files: FileEntry[]; truncated: boolean }
export type AccessKey = { id: string; name: string; buckets: (Perms & { id: string; name: string })[] }
export type Cluster = {
  health: {
    status: string; knownNodes: number; connectedNodes: number; storageNodes: number; storageNodesUp: number
    partitions: number; partitionsQuorum: number; partitionsAllOk: number
  }
  nodes: {
    id: string; hostname: string; zone: string; version: string; up: boolean
    capacity: number; diskTotal: number; diskFree: number; resyncQueue: number
  }[]
  endpoints: { label: string; url: string }[]
  replicationFactor: number
}
export type Me = { user: string; version: string; s3Url: string; region: string }

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

/** Called when the session ends, so the app can go back to the login screen. */
let onExpired = () => {}
export const setOnExpired = (fn: () => void) => { onExpired = fn }

const CSRF = { 'X-Garage-Console': '1' }

export async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch('/api/v1' + path, {
    method,
    headers: body === undefined ? CSRF : { ...CSRF, 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (!res.ok) {
    // The session probe and the login itself are answered by the caller: resetting there would loop.
    if (res.status === 401 && !path.startsWith('/auth/')) onExpired()
    const data = await res.json().catch(() => null)
    throw new ApiError(res.status, data?.error ?? `Erro ${res.status}`)
  }
  return (res.status === 204 ? undefined : await res.json()) as T
}

const keyed = (bucket: string, what: string, key: string) => `/buckets/${bucket}/${what}?key=${encodeURIComponent(key)}`

export const downloadUrl = (bucket: string, key: string, inline = false) =>
  '/api/v1' + keyed(bucket, 'download', key) + (inline ? '&inline=true' : '')

export async function readText(bucket: string, key: string): Promise<string> {
  const res = await fetch('/api/v1' + keyed(bucket, 'object', key))
  if (!res.ok) throw new ApiError(res.status, 'Não foi possível abrir o arquivo.')
  return res.text()
}

/** XMLHttpRequest because fetch reports no upload progress. */
export function upload(bucket: string, key: string, body: Blob, onProgress?: (sent: number) => void): Promise<void> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('PUT', '/api/v1' + keyed(bucket, 'object', key))
    xhr.setRequestHeader('X-Garage-Console', '1')
    if (body.type) xhr.setRequestHeader('Content-Type', body.type)
    xhr.upload.onprogress = (e) => onProgress?.(e.loaded)
    xhr.onerror = () => reject(new ApiError(0, 'Falha de rede no envio.'))
    xhr.onload = () => {
      if (xhr.status < 300) return resolve()
      if (xhr.status === 401) onExpired()
      let message = `Erro ${xhr.status}`
      try { message = JSON.parse(xhr.responseText).error ?? message } catch { /* not JSON */ }
      reject(new ApiError(xhr.status, message))
    }
    xhr.send(body)
  })
}
