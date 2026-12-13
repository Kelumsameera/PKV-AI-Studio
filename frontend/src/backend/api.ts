// Client for the Go core's loopback API.
import type { Clip, Marker, Operation, Project, Props, Rational, Settings, Track } from '@/model/types'

export interface CoreProject {
  schemaVersion: number
  name: string
  revision: number
  settings: Settings
  assets: {
    id: string; kind: 'video' | 'audio' | 'image' | 'offline'; path?: string; durationUs?: number
    width?: number; height?: number; fps?: Rational; hasAudio?: boolean
  }[]
  timeline: { markers?: Marker[]; tracks: (Omit<Track, 'name' | 'clips'> & { name?: string; clips: (Clip & { mask?: Props['mask'] })[] })[] }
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
  /** The file no longer reads; recover restores its last good copy. */
  damaged?: boolean
}

export interface Outcome {
  revision: number
  dryRun: boolean
  results: { op: string; value: unknown }[]
}

/** Replaces characters Windows forbids in file names; Sinhala names are fine. */
export const fileName = (name: string, extension = 'json') =>
  `${name.trim().replace(/[<>:"/\\|?*\p{Cc}]/gu, '-').replace(/^\.+|[. ]+$/g, '')}.${extension}`

export interface RenderRequest {
  file: string
  shortSide?: number
  fps?: Rational
  codec?: 'h264' | 'hevc'
  encoder?: string
  renderer?: 'auto' | 'cpu' | 'd3d11'
  quality?: string
  videoBitrate?: number
  startUs?: number
  endUs?: number
}

export interface RenderJob {
  id: string
  project: string
  output: string
  state: 'queued' | 'running' | 'verifying' | 'done' | 'failed' | 'cancelled'
  framesDone: number
  framesTotal: number
  encoder?: string
  renderer?: string
  error?: string
  created: string
  remainingMs?: number
  result?: {
    elapsedMs: number
    note?: string
    file: { durationUs: number; sizeBytes: number; videoCodec: string; width: number; height: number; fps: Rational; frames: number; audioCodec?: string; peakDb?: number }
  }
}

export interface ProxyState {
  assetId: string
  state: 'queued' | 'making' | 'ready' | 'failed'
  error?: string
}
/** Assets, as file/asset, whose preview uses a smaller copy. */
export const proxied = new Set<string>()

export interface Provider {
  id: string
  name: string
  endpoint?: string
  model?: string
  needsKey: boolean
  hasKey: boolean
  local: boolean
  contextTokens?: number
  maxTokens?: number
  timeoutSeconds?: number
}
export type AiMode = 'quick' | 'smart' | 'director'
export interface Warmth { ready: boolean; loadMs?: number; sizeBytes?: number; gpuBytes?: number }

export interface AiPlan {
  id: string
  revision: number
  provider: string
  model: string
  prompt: string
  summary: string
  steps: { label: string; operations: Operation[] }[]
  unavailable: string[]
  mode: AiMode
  usage: { input: number; output: number; loadMs?: number; promptMs?: number; generateMs?: number; firstTokenMs?: number; contextTokens?: number }
  offered: number
  contextChars: number
  attempts: number
  elapsedMs: number
}
export interface AiEvent {
  type: 'stage' | 'attempt' | 'text' | 'plan' | 'error'
  text?: string
  attempt?: number
  plan?: AiPlan
}
export interface AiEntry {
  time: string
  provider: string
  model: string
  prompt: string
  summary: string
  operations: Operation[]
  revision?: number
  error?: string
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

/** The core stores the mask shape beside the numeric properties and exact integer times. */
function look({ props, ...clip }: Record<string, any>) {
  if (!props) return clip
  const { mask, ...numbers } = props
  return { ...clip, props: numbers, ...(mask !== undefined && { mask }) }
}

function toCore({ op, params }: Operation): Operation {
  let p: Record<string, any> = params
  if (op === 'clip.insert') p = { ...p, clip: look(p.clip) }
  if (op === 'clip.update') {
    p = look(p)
    // JSON cannot carry undefined, which clears a field in this interface.
    if ('transition' in p && !p.transition) p.transition = { type: 'none', durationUs: 0 }
    if ('effects' in p && !p.effects) p.effects = []
    if ('keys' in p && !p.keys) p.keys = {}
  }
  return { op, params: JSON.parse(JSON.stringify(p, (k, v) => (typeof v === 'number' && k.endsWith('Us') ? Math.round(v) : v))) }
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
    call<Outcome>('POST', `${at(file)}/edit`, { operations: operations.map(toCore), baseRevision, dryRun }),
  recover: (file: string) => call<{ revision: number; kept?: string }>('POST', `${at(file)}/recover`),
  undo: (file: string) => call<CoreProject>('POST', `${at(file)}/undo`),
  redo: (file: string) => call<CoreProject>('POST', `${at(file)}/redo`),
  upload: (f: File) => call<{ path: string }>('PUT', `/uploads/${encodeURIComponent(f.name)}`, f),
  renders: () => call<RenderJob[]>('GET', '/renders'),
  startRender: (file: string, request: RenderRequest) => call<RenderJob>('POST', `${at(file)}/renders`, request),
  cancelRender: (id: string) => call<RenderJob>('POST', `/renders/${encodeURIComponent(id)}/cancel`),
  renderUrl: (id: string) => `/api/renders/${encodeURIComponent(id)}/file`,
  frameUrl: (file: string, atUs: number, shortSide: number, revision: number) => `/api${at(file)}/frame?atUs=${Math.round(atUs)}&shortSide=${shortSide}&r=${revision}`,
  providers: () => call<Provider[]>('GET', '/assistant/providers'),
  configureProvider: (id: string, change: { endpoint?: string; model?: string; key?: string; limits?: { contextTokens?: number; maxTokens?: number; timeoutSeconds?: number } }) => call<Provider>('PUT', `/assistant/providers/${id}`, change),
  warm: (id: string) => call<Warmth>('POST', `/assistant/providers/${id}/warm`),
  models: (id: string) => call<string[] | null>('GET', `/assistant/providers/${id}/models`),
  aiHistory: (file: string) => call<AiEntry[]>('GET', `${at(file)}/assistant/history`),
  applyPlan: (file: string, id: string) => call<Outcome>('POST', `${at(file)}/assistant/plans/${id}/apply`),
  /** Streams a model's work on a plan. Aborting stops the model. */
  plan: async (file: string, ask: { provider: string; prompt: string; selection: string[]; playheadUs: number; mode: AiMode }, onEvent: (e: AiEvent) => void, signal: AbortSignal) => {
    const res = await fetch(`/api${at(file)}/assistant/plans`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(ask), signal })
    if (!res.ok || !res.body) throw new ApiError('failed', (await res.json().catch(() => null))?.error?.message ?? 'the PKV core is not running')
    const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
    for (let rest = ''; ; ) {
      const { done, value } = await reader.read()
      const lines = (rest + (value ?? '')).split('\n')
      rest = done ? '' : lines.pop()!
      for (const line of lines) if (line.trim()) onEvent(JSON.parse(line) as AiEvent)
      if (done) return
    }
  },
  captionsUrl: (file: string, format: 'srt' | 'vtt') => `/api${at(file)}/captions?format=${format}`,
  proxies: (file: string, create: boolean) => call<ProxyState[]>(create ? 'POST' : 'GET', `${at(file)}/proxies`),
  mediaUrl: (file: string, asset: string) => `/api${at(file)}/media/${encodeURIComponent(asset)}${proxied.has(`${file}/${asset}`) ? '?proxy' : ''}`,
}

/** Converts a core project to the editor's shape. */
export function fromCore(file: string, core: CoreProject): Project {
  const assets = core.assets.map((a) => ({
    id: a.id, kind: a.kind, name: a.path?.split('/').pop() ?? a.id, durationUs: a.durationUs ?? 0,
    width: a.width, height: a.height, hasAudio: a.hasAudio, url: a.kind === 'offline' ? undefined : api.mediaUrl(file, a.id),
  }))
  return {
    name: core.name, revision: core.revision, settings: core.settings, assets,
    markers: core.timeline.markers,
    tracks: core.timeline.tracks.map((t) => ({
      ...t,
      name: t.name ?? '',
      clips: t.clips.map(({ mask, ...c }) => ({
        ...c,
        name: c.name ?? assets.find((a) => a.id === c.assetId)?.name,
        props: mask ? { ...c.props, mask } : c.props,
      })),
    })),
  }
}
