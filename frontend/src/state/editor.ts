import { create } from 'zustand'
import { api, ApiError, type AiPlan, fromCore, proxied, type ProxyState, type Hardware, type RenderJob, type RenderRequest } from '@/backend/api'
import { demoProject } from '@/dev/demo'
import { applyOps, newId } from '@/model/ops'
import { projectEnd } from '@/model/time'
import type { Asset, Operation, Project } from '@/model/types'
import { transport } from './transport'

/** Where the open project lives: the browser-only demo, or a file owned by the core. */
export type Source = { kind: 'demo' } | { kind: 'core'; file: string }
export interface LogEntry {
  id: number
  time: string
  level: 'info' | 'error'
  text: string
}
interface Step {
  project: Project
  label: string
}

interface Editor {
  project: Project
  source: Source
  selection: string[]
  past: Step[]
  future: Step[]
  saving: boolean
  core: 'checking' | 'online' | 'offline'
  /** Whether the core has the native render engine. */
  engine: boolean
  hardware?: Hardware
  log: LogEntry[]
  toast?: { id: number; text: string; error: boolean }
  select: (ids: string[]) => void
  /** Applies one undoable transaction. Edits sharing a merge key become one undo step. */
  run: (ops: Operation[], label: string, merge?: string) => Promise<boolean>
  undo: () => Promise<void>
  redo: () => Promise<void>
  /** Applies an approved AI plan as one undoable edit. */
  applyPlan: (plan: AiPlan) => Promise<void>
  /** Saves edits that are still waiting, so the core sees the current project. */
  settle: () => Promise<boolean>
  /** Preview copies of large videos in the open project. */
  proxies: ProxyState[]
  syncProxies: (create: boolean) => Promise<void>
  open: (project: Project, source: Source) => void
  openCore: (file: string) => Promise<void>
  /** Copies the open demo project, with its media, into a project file. */
  saveToCore: (file: string, name: string) => Promise<void>
  startRender: (request: RenderRequest) => Promise<RenderJob>
  importFiles: (files: Iterable<File>) => Promise<void>
  notify: (text: string, error?: boolean) => void
  addLog: (text: string, level?: LogEntry['level']) => void
  checkCore: () => Promise<void>
  /** Picks up edits made by the command line or an AI client. */
  syncCore: () => Promise<void>
}

const STORAGE = 'pkv.demo-project.v1'
let counter = 0
let lastMerge = { key: '', at: 0 }
// Core edits are sent one at a time, so each uses the revision the last produced.
let queue: Promise<unknown> = Promise.resolve()
// A slider drag on a core project shows at once and is saved as one edit when it pauses.
let pending: { key: string; ops: Operation[]; label: string; timer: number } | undefined
const MERGE_MS = 350
const LAST = 'pkv.last-project'

function restore(): Project {
  try {
    const saved = JSON.parse(localStorage.getItem(STORAGE) ?? 'null') as Project | null
    if (saved?.tracks && saved.assets && saved.settings) return saved
  } catch {
    // Unreadable storage falls back to the original demo.
  }
  return demoProject()
}

export const errorText = (e: unknown) => (e instanceof Error ? e.message : String(e))

export const useEditor = create<Editor>((set, get) => {
  const commit = (project: Project, label: string, merge?: string) => {
    const now = performance.now()
    const merged = !!merge && merge === lastMerge.key && now - lastMerge.at < 900
    lastMerge = { key: merge ?? '', at: now }
    set((s) => ({ project, past: merged ? s.past : [...s.past.slice(-99), { project: s.project, label }], future: [] }))
  }
  const serial = <T>(task: () => Promise<T>) => {
    const next = queue.then(task, task)
    queue = next.catch(() => undefined)
    return next
  }
  /** Shows edits that are not saved yet, without advancing the saved revision. */
  const preview = (project: Project, ops: Operation[]) => ({ ...applyOps(project, ops), revision: project.revision })
  const reload = async (file: string) => {
    const project = fromCore(file, await api.load(file))
    const { source } = get()
    if (source.kind !== 'core' || source.file !== file) return
    set({ project: pending ? preview(project, pending.ops) : project })
  }
  const send = (file: string, ops: Operation[]) =>
    serial(async () => {
      set({ saving: true })
      // The editor may have moved to another project while this edit waited.
      const { source, project } = get()
      await api.edit(file, ops, source.kind === 'core' && source.file === file ? project.revision : undefined)
      await reload(file)
    })
  const failed = async (e: unknown, file: string, label: string) => {
    const { notify, addLog } = get()
    await reload(file).catch(() => undefined)
    if (e instanceof ApiError && e.code === 'revision_mismatch') notify('The project changed elsewhere, so it was reloaded. Please repeat the edit.', true)
    else notify(errorText(e), true)
    addLog(`${label} failed: ${errorText(e)}`, 'error')
  }
  /** Saves the waiting edit. Returns false if it could not be saved. */
  const flush = async () => {
    const { source, addLog } = get()
    if (!pending || source.kind !== 'core') return true
    const { ops, label, timer } = pending
    clearTimeout(timer)
    pending = undefined
    try {
      await send(source.file, ops)
      addLog(`${label} (${[...new Set(ops.map((o) => o.op))].join(', ')})`)
      return true
    } catch (e) {
      await failed(e, source.file, label)
      return false
    } finally {
      set({ saving: !!pending })
    }
  }
  const coreStep = async (file: string, step: 'undo' | 'redo') => {
    await flush()
    await serial(async () => {
      try {
        set({ project: fromCore(file, await api[step](file)) })
      } catch (e) {
        get().notify(errorText(e), true)
      }
    })
  }

  return {
    project: restore(),
    source: { kind: 'demo' },
    selection: [],
    past: [],
    future: [],
    saving: false,
    core: 'checking',
    engine: false,
    log: [],
    proxies: [],

    select: (ids) => {
      // Selecting one clip of a group selects all of it.
      const clips = get().project.tracks.flatMap((t) => t.clips)
      const groups = new Set(clips.filter((c) => c.group && ids.includes(c.id)).map((c) => c.group))
      set({ selection: groups.size ? [...ids, ...clips.filter((c) => groups.has(c.group) && !ids.includes(c.id)).map((c) => c.id)] : ids })
    },

    run: async (ops, label, merge) => {
      const { source, notify, addLog } = get()
      try {
        if (source.kind === 'demo') commit(applyOps(get().project, ops), label, merge)
        else if (merge) {
          if (pending && pending.key !== merge) await flush()
          set({ project: preview(get().project, ops), saving: true })
          clearTimeout(pending?.timer)
          pending = { key: merge, ops, label, timer: window.setTimeout(() => void flush(), MERGE_MS) }
        } else {
          await flush()
          await send(source.file, ops)
        }
        if (!merge) addLog(`${label} (${[...new Set(ops.map((o) => o.op))].join(', ')})`)
        const ids = new Set(get().project.tracks.flatMap((t) => t.clips.map((c) => c.id)))
        if (get().selection.some((id) => !ids.has(id))) set((s) => ({ selection: s.selection.filter((id) => ids.has(id)) }))
        return true
      } catch (e) {
        if (source.kind === 'core') await failed(e, source.file, label)
        else {
          notify(errorText(e), true)
          addLog(`${label} failed: ${errorText(e)}`, 'error')
        }
        return false
      } finally {
        if (get().saving && !pending) set({ saving: false })
      }
    },

    undo: async () => {
      const { source, past, future, project } = get()
      lastMerge.key = ''
      if (source.kind === 'core') return coreStep(source.file, 'undo')
      const step = past.at(-1)
      if (step) set({ project: step.project, past: past.slice(0, -1), future: [{ project, label: step.label }, ...future] })
    },
    redo: async () => {
      const { source, past, future, project } = get()
      if (source.kind === 'core') return coreStep(source.file, 'redo')
      const step = future[0]
      if (step) set({ project: step.project, past: [...past, { project, label: step.label }], future: future.slice(1) })
    },

    settle: () => flush(),
    syncProxies: async (create) => {
      const { source } = get()
      if (source.kind !== 'core') return set({ proxies: [] })
      const proxies = await api.proxies(source.file, create)
      if (get().source !== source) return
      const before = proxied.size
      for (const p of proxies) if (p.state === 'ready') proxied.add(`${source.file}/${p.assetId}`)
      set((s) => ({
        proxies,
        ...(proxied.size !== before && { project: { ...s.project, assets: s.project.assets.map((a) => (a.url ? { ...a, url: api.mediaUrl(source.file, a.id) } : a)) } }),
      }))
    },
    applyPlan: async (plan) => {
      const { source, addLog } = get()
      if (source.kind !== 'core') throw new Error('save the project as a file first')
      await flush()
      await serial(async () => {
        await api.applyPlan(source.file, plan.id)
        await reload(source.file)
      })
      addLog(`AI plan applied: ${plan.summary || plan.prompt}`)
    },

    open: (project, source) => {
      void flush()
      localStorage.setItem(LAST, source.kind === 'core' ? source.file : '')
      transport.pause()
      transport.seek(0)
      // Both demo projects share one browser slot, so replacing one stays undoable.
      set((s) => ({
        project, source, selection: [], future: [],
        past: s.source.kind === 'demo' && source.kind === 'demo' ? [...s.past.slice(-99), { project: s.project, label: 'Open project' }] : [],
      }))
    },
    openCore: async (file) => {
      await flush()
      get().open(fromCore(file, await api.load(file)), { kind: 'core', file })
    },
    startRender: async (request) => {
      const { source, addLog } = get()
      if (source.kind !== 'core') throw new Error('save the project as a file first')
      // The export must include edits that are still being saved.
      if (!(await flush())) throw new Error('The last edit could not be saved, so nothing was exported. Check the timeline and try again.')
      const job = await serial(() => api.startRender(source.file, request))
      addLog(`Export queued: ${job.output}`)
      return job
    },
    saveToCore: async (file, name) => {
      const { project } = get()
      // The file is created last, so a failure leaves no empty project behind.
      const offline = project.assets.find((a) => !a.url)
      if (offline) throw new Error(`${offline.name} is offline. Import it again or remove it first.`)
      if ((await api.projects()).some((p) => p.file.toLowerCase() === file.toLowerCase())) throw new Error(`${file} already exists. Choose another name.`)
      const ops: Operation[] = []
      for (const a of project.assets) {
        const media = await (await fetch(a.url!)).blob()
        const { path } = await api.upload(new File([media], a.name))
        ops.push({ op: 'media.import', params: { id: a.id, path } })
      }
      const { markers = [] } = project
      for (const { clips, id, kind, name, muted, hidden, solo, locked } of project.tracks) {
        ops.push({ op: 'track.add', params: { id, kind, name } })
        for (const clip of clips) ops.push({ op: 'clip.insert', params: { trackId: id, clip } })
        ops.push({ op: 'track.update', params: { trackId: id, muted, hidden, solo, locked } })
      }
      for (const { id, audio } of project.tracks) if (audio) ops.push({ op: 'track.audio', params: { trackId: id, ...audio } })
      for (const m of markers) ops.push({ op: 'marker.add', params: { ...m } })
      await api.create(file, name, project.settings)
      if (ops.length) await api.edit(file, ops, 0)
      await get().openCore(file)
    },

    importFiles: async (files) => {
      const { source, notify, addLog } = get()
      for (const file of files) {
        if (source.kind === 'core') {
          try {
            const { path } = await api.upload(file)
            await get().run([{ op: 'media.import', params: { path } }], `Import ${file.name}`)
          } catch (e) {
            notify(`${file.name}: ${errorText(e)}`, true)
          }
          continue
        }
        const asset = await probe(file)
        if (!asset) {
          notify(`${file.name} is not media this browser can open`, true)
          continue
        }
        set((s) => ({ project: { ...s.project, assets: [...s.project.assets, asset] } }))
        addLog(`Opened ${file.name} for this browser session`)
      }
    },

    notify: (text, error = false) => set({ toast: { id: ++counter, text, error } }),
    addLog: (text, level = 'info') =>
      set((s) => ({ log: [...s.log.slice(-299), { id: ++counter, time: new Date().toLocaleTimeString(), level, text }] })),

    syncCore: async () => {
      const { source } = get()
      if (source.kind !== 'core' || pending || get().saving) return
      await serial(async () => {
        const core = await api.load(source.file)
        const now = get()
        if (pending || now.source !== source || core.revision === now.project.revision) return
        set({ project: fromCore(source.file, core) })
        now.notify('Updated with changes made outside this window')
        now.addLog(`Loaded revision ${core.revision}, edited outside this window`)
      }).catch(() => undefined)
    },

    checkCore: async () => {
      try {
        const { renderEngine } = await api.health()
        const first = get().core === 'checking'
        if (get().core !== 'online') get().addLog('Connected to the PKV core API')
        set({ core: 'online', engine: renderEngine })
        // Carry on with the project from last time; every edit to it was saved as it was made.
        const last = localStorage.getItem(LAST)
        if (first && last && get().source.kind === 'demo') await get().openCore(last).catch(() => localStorage.removeItem(LAST))
        if (!get().hardware) set({ hardware: await api.hardware() })
      } catch {
        set({ core: 'offline', engine: false })
      }
    },
  }
})

/** Reads local media with the browser's own decoders. */
function probe(file: File): Promise<Asset | undefined> {
  const kind = file.type.split('/')[0]
  const url = URL.createObjectURL(file)
  const base = { id: newId('asset'), name: file.name, url, folder: 'Imported' }
  return new Promise((resolve) => {
    const fail = () => {
      URL.revokeObjectURL(url)
      resolve(undefined)
    }
    if (kind === 'image') {
      const img = new Image()
      img.onload = () => resolve({ ...base, kind: 'image', durationUs: 0, width: img.naturalWidth, height: img.naturalHeight })
      img.onerror = fail
      img.src = url
    } else if (kind === 'video' || kind === 'audio') {
      const el = document.createElement(kind)
      el.preload = 'metadata'
      el.onloadedmetadata = () => {
        if (!Number.isFinite(el.duration)) return fail()
        const size = el instanceof HTMLVideoElement ? { width: el.videoWidth, height: el.videoHeight } : {}
        resolve({ ...base, kind, durationUs: Math.floor(el.duration * 1e6), hasAudio: true, ...size })
      }
      el.onerror = fail
      el.src = url
    } else fail()
  })
}

const syncEnd = (p: Project) => void (transport.endUs = projectEnd(p))
syncEnd(useEditor.getState().project)

let saveTimer = 0
useEditor.subscribe((s, before) => {
  if (s.project === before.project) return
  syncEnd(s.project)
  if (s.source.kind !== 'demo') return
  clearTimeout(saveTimer)
  saveTimer = window.setTimeout(() => {
    // Files opened from disk live only as long as the page does.
    const assets = s.project.assets.map((a) => (a.url?.startsWith('blob:') ? { ...a, url: undefined, kind: 'offline' as const } : a))
    try {
      localStorage.setItem(STORAGE, JSON.stringify({ ...s.project, assets }))
    } catch {
      // Storage may be full or disabled; editing continues without autosave.
    }
  }, 500)
})
