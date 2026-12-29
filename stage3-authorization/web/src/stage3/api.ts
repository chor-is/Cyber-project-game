import axios, { isAxiosError } from 'axios'

export type Cell = { right: string; object: string; gained: boolean }
export type FileMeta = { id: string; name: string; level: number; label: string }

export type GameState = {
  activeRole: string
  assignedRoles: string[]
  roles: string[]
  clearance: number
  clearanceLabel: string
  files: FileMeta[]
  matrix: Record<string, Cell[]>
  completed: boolean
}

export type Outcome = { ok: boolean; code: string; reason: string }
export type OpenedFile = Outcome & { id: string; name: string; content: string; flag?: string }

export type LogEntry = {
  id: number
  action: string
  detail: string
  role: string
  allowed: boolean
  rule: string
  at: string
}

export function createApi(baseURL: string) {
  const http = axios.create({ baseURL, withCredentials: true, timeout: 10000 })
  return {
    state: async () => (await http.get<GameState>('/state')).data,
    logs: async () => (await http.get<{ logs: LogEntry[] }>('/logs')).data.logs,
    file: async (id: string) =>
      (await http.get<OpenedFile>(`/files/${encodeURIComponent(id)}`)).data,
    post: async (path: string, body: object) =>
      (await http.post<{ code: string; reason: string }>(path, body)).data,
  }
}

export type Api = ReturnType<typeof createApi>

export type Failure =
  | { kind: 'locked'; reason: string }
  | { kind: 'unauthorized'; reason: string }
  | { kind: 'denied'; outcome: Outcome }
  | { kind: 'error'; reason: string }

export function classify(error: unknown): Failure {
  if (isAxiosError(error) && error.response) {
    const { status } = error.response
    const data = (error.response.data ?? {}) as { code?: string; reason?: string }
    const reason = data.reason ?? `เซิร์ฟเวอร์ตอบกลับผิดพลาด (${status})`
    if (data.code === 'STAGE_LOCKED') return { kind: 'locked', reason }
    if (status === 401) return { kind: 'unauthorized', reason }
    if (data.code && data.code !== 'INTERNAL') {
      return { kind: 'denied', outcome: { ok: false, code: data.code, reason } }
    }
    return { kind: 'error', reason }
  }
  return { kind: 'error', reason: 'ติดต่อเซิร์ฟเวอร์ไม่ได้ ตรวจสอบเครือข่ายแล้วลองอีกครั้ง' }
}
