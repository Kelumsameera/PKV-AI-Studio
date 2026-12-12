// Client for the Go core's loopback API.
import type { Clip, Operation, Project, Rational, Settings, Track } from '@/model/types'

export interface CoreProject {
  schemaVersion: number
  name: string
  revision: number
  settings: Settings
  assets: {
    id: string; kind: 'video' | 'audio' | 'image' | 'offline'; path?: string; durationUs?: number
    width?: number; height?: number; fps?: Rational; hasAudio?: boolean
  }[]
  timeline: { tracks: (Omit<Track, 'name'> & { name?: string })[] }
}

export interface Hardware {
  cpu?: string
  ramBytes?: number
  gpus?: { name: string; driver?: string }[]
  os: string
  arch: string
  logicalCpus: number
  probedWith: string
  encoders: { name: string; vendor: string; verified: boolean; probeMs: number; error?: string }[]
}

export interface ProjectFile {
  file: string
  name: string
  modified: string
  settings: Settings
}

export interface Outcome {
  revision: number
  dryRun: boolean
  results: { op: string; value: unknown }[]
}

export class ApiError extends Error {
  constructor(readonly code: string, message: string) {
    super(message)
  }
}

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response
  try {
    res = await fetch(`/api${path}`, {
      method,
      headers: body === undefined || body instanceof Blob ? {} : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : body instanceof Blob ? body : JSON.stringify(body),
    })
  } catch {
    throw new ApiError('offline', 'the PKV core is not running')
  }
  const data = await res.json().catch(() => null)
  if (!res.ok || data === null) throw new ApiError(data?.error?.code ?? 'offline', data?.error?.message ?? 'the PKV core is not running')
  return data as T
}

const at = (file: string) => `/projects/${encodeURIComponent(file)}`

export const api = {
  health: () => call<{ status: string; renderEngine: boolean }>('GET', '/health'),
  hardware: () => call<Hardware>('GET', '/hardware'),
  operations: () => call<{ op: string; description: string; params: { properties?: Record<string, unknown>; required?: string[] } }[]>('GET', '/operations'),
  projects: () => call<ProjectFile[]>('GET', '/projects'),
  create: (file: string, name: string, settings: Settings) => call<CoreProject>('POST', '/projects', { file, name, settings }),
  load: (file: string) => call<CoreProject>('GET', at(file)),
  edit: (file: string, operations: Operation[], baseRevision?: number, dryRun = false) =>
    call<Outcome>('POST', `${at(file)}/edit`, { operations, baseRevision, dryRun }),
  undo: (file: string) => call<CoreProject>('POST', `${at(file)}/undo`),
  redo: (file: string) => call<CoreProject>('POST', `${at(file)}/redo`),
  upload: (f: File) => call<{ path: string }>('PUT', `/uploads/${encodeURIComponent(f.name)}`, f),
  mediaUrl: (file: string, asset: string) => `/api${at(file)}/media/${encodeURIComponent(asset)}`,
}

/** Converts a core project, keeping preview-only clip fields from the last state. */
export function fromCore(file: string, core: CoreProject, previous?: Project): Project {
  const extras = new Map<string, Clip>(previous?.tracks.flatMap((t) => t.clips.map((c) => [c.id, c] as const)))
  const assets = core.assets.map((a) => ({
    id: a.id, kind: a.kind, name: a.path?.split('/').pop() ?? a.id, durationUs: a.durationUs ?? 0,
    width: a.width, height: a.height, hasAudio: a.hasAudio, url: a.kind === 'offline' ? undefined : api.mediaUrl(file, a.id),
  }))
  return {
    name: core.name, revision: core.revision, settings: core.settings, assets,
    tracks: core.timeline.tracks.map((t) => ({
      ...t,
      name: t.name ?? '',
      clips: t.clips.map((c) => {
        const { props, keys, effects, transition } = extras.get(c.id) ?? ({} as Partial<Clip>)
        return { ...c, name: assets.find((a) => a.id === c.assetId)?.name, props, keys, effects, transition }
      }),
    })),
  }
}
