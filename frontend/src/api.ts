export interface Scoreboard {
  id: number
  slug: string
  title: string
  category: string
  year: number
  type: 'cms' | 'domjudge'
  external_url?: string
  status: 'draft' | 'published'
}

export interface Source {
  id: number
  type: 'cms' | 'domjudge'
  url?: string
  dj_api_base?: string
  dj_contest_id?: string
  dj_api_user?: string
  has_api_secret: boolean
  default_title?: string
  default_category?: string
  last_fetched_at?: string
}

export interface Job {
  id: number
  source_id: number
  type: string
  source_url: string
  scoreboard_id: number
  status: 'pending' | 'running' | 'succeeded' | 'failed'
  log?: string
  created_at: string
  finished_at?: string
}

async function req<T>(method: string, path: string, body?: any): Promise<T> {
  const opts: RequestInit = {
    method,
    credentials: 'include',
    headers: {},
  }
  if (body !== undefined) {
    if (body instanceof FormData) {
      opts.body = body
    } else {
      opts.headers = { 'Content-Type': 'application/json' }
      opts.body = JSON.stringify(body)
    }
  }
  const res = await fetch(path, opts)
  const text = await res.text()
  const data = text ? JSON.parse(text) : null
  if (!res.ok) {
    const msg = (data && data.error) || `${res.status} ${res.statusText}`
    throw new Error(msg)
  }
  return data as T
}

export const api = {
  listScoreboards: (params: Record<string, string> = {}) => {
    const qs = new URLSearchParams(params).toString()
    return req<{ items: Scoreboard[] }>('GET', `/api/scoreboards${qs ? '?' + qs : ''}`)
  },
  getScoreboard: (slug: string) => req<Scoreboard>('GET', `/api/scoreboards/${slug}`),
  getScoreboardData: (slug: string) =>
    req<Record<string, any>>('GET', `/api/scoreboards/${slug}/scoreboard-data`),

  login: (username: string, password: string) =>
    req<{ ok: boolean }>('POST', '/api/admin/login', { username, password }),
  logout: () => req<{ ok: boolean }>('POST', '/api/admin/logout'),
  me: () => req<{ id: number; ok: boolean }>('GET', '/api/admin/me'),

  adminListScoreboards: (params: Record<string, string> = {}) => {
    const qs = new URLSearchParams(params).toString()
    return req<{ items: Scoreboard[] }>('GET', `/api/admin/scoreboards${qs ? '?' + qs : ''}`)
  },
  updateScoreboard: (id: number, patch: Partial<Scoreboard>) =>
    req<{ ok: boolean }>('PATCH', `/api/admin/scoreboards/${id}`, patch),
  deleteScoreboard: (id: number) => req<{ ok: boolean }>('DELETE', `/api/admin/scoreboards/${id}`),
  uploadZip: (form: FormData) =>
    req<{ id: number; slug: string }>('POST', '/api/admin/scoreboards/upload', form),

  listSources: () => req<{ items: Source[] }>('GET', '/api/admin/sources'),
  createSource: (body: any) => req<{ id: number }>('POST', '/api/admin/sources', body),
  updateSource: (id: number, body: any) => req<{ ok: boolean }>('PATCH', `/api/admin/sources/${id}`, body),
  deleteSource: (id: number) => req<{ ok: boolean }>('DELETE', `/api/admin/sources/${id}`),
  fetchSource: (id: number, body: any) =>
    req<{ job_id: number; scoreboard_id: number }>('POST', `/api/admin/sources/${id}/fetch`, body),

  listJobs: () => req<{ items: Job[] }>('GET', '/api/admin/jobs'),
  getJob: (id: number) => req<Job>('GET', `/api/admin/jobs/${id}`),
}