import { create } from 'zustand'
import { api, ApiError, fromCore, type Hardware } from '@/backend/api'
import { demoProject } from '@/dev/demo'
import { applyOps, CORE_OPS, newId } from '@/model/ops'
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
  hardware?: Hardware
  log: LogEntry[]
  toast?: { id: number; text: string; error: boolean }
  select: (ids: string[]) => void
  /** Applies one undoable transaction. Edits sharing a merge key become one undo step. */
  run: (ops: Operation[], label: string, merge?: string) => Promise<boolean>
  undo: () => Promise<void>
  redo: () => Promise<void>
  open: (project: Project, source: Source) => void
  openCore: (file: string) => Promise<void>
  importFiles: (files: Iterable<File>) => Promise<void>
  notify: (text: string, error?: boolean) => void
  addLog: (text: string, level?: LogEntry['level']) => void
  checkCore: () => Promise<void>
}

const STORAGE = 'pkv.demo-project.v1'
let counter = 0
let lastMerge = { key: '', at: 0 }
// Core edits are sent one at a time, so each uses the revision the last produced.
let queue: Promise<unknown> = Promise.resolve()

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
  const reload = async (file: string) => set({ project: fromCore(file, await api.load(file), get().project) })
  const coreStep = (file: string, step: 'undo' | 'redo') =>
    serial(async () => {
      try {
        set({ project: fromCore(file, await api[step](file), get().project) })
      } catch (e) {
        get().notify(errorText(e), true)
      }
    })

  return {
    project: restore(),
    source: { kind: 'demo' },
    selection: [],
    past: [],
    future: [],
    saving: false,
    core: 'checking',
    log: [],

    select: (selection) => set({ selection }),

    run: async (ops, label, merge) => {
      const { source, notify, addLog } = get()
      try {
        if (source.kind === 'demo') {
          commit(applyOps(get().project, ops), label, merge)
        } else {
          const unsupported = ops.find((o) => !CORE_OPS.has(o.op))
          // Applying it only on screen would look saved and then be lost on reload.
          if (unsupported) throw new Error('Saved projects cannot store titles, looks, effects, transitions or keyframes yet. These work in demo projects.')
          await serial(async () => {
            set({ saving: true })
            await api.edit(source.file, ops, get().project.revision)
            await reload(source.file)
          })
        }
        if (!merge) addLog(`${label} (${[...new Set(ops.map((o) => o.op))].join(', ')})`)
        const ids = new Set(get().project.tracks.flatMap((t) => t.clips.map((c) => c.id)))
        if (get().selection.some((id) => !ids.has(id))) set((s) => ({ selection: s.selection.filter((id) => ids.has(id)) }))
        return true
      } catch (e) {
        if (e instanceof ApiError && e.code === 'revision_mismatch' && source.kind === 'core') {
          await reload(source.file).catch(() => undefined)
          notify('The project changed elsewhere, so it was reloaded. Please repeat the edit.', true)
        } else notify(errorText(e), true)
        addLog(`${label} failed: ${errorText(e)}`, 'error')
        return false
      } finally {
        if (get().saving) set({ saving: false })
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

    open: (project, source) => {
      transport.pause()
      transport.seek(0)
      // Both demo projects share one browser slot, so replacing one stays undoable.
      set((s) => ({
        project, source, selection: [], future: [],
        past: s.source.kind === 'demo' && source.kind === 'demo' ? [...s.past.slice(-99), { project: s.project, label: 'Open project' }] : [],
      }))
    },
    openCore: async (file) => get().open(fromCore(file, await api.load(file)), { kind: 'core', file }),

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

    checkCore: async () => {
      try {
        await api.health()
        if (get().core !== 'online') get().addLog('Connected to the PKV core API')
        set({ core: 'online' })
        if (!get().hardware) set({ hardware: await api.hardware() })
      } catch {
        set({ core: 'offline' })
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
