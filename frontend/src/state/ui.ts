import { create } from 'zustand'

export type DialogName =
  | 'welcome' | 'new-project' | 'save' | 'project-settings' | 'export' | 'queue' | 'performance' | 'ai-providers'
  | 'mcp' | 'shortcuts' | 'templates' | 'preferences' | 'about'
export type Profile = 'low' | 'balanced' | 'high' | 'custom'
export type LibraryTab =
  | 'media' | 'audio' | 'text' | 'captions' | 'effects' | 'transitions' | 'filters' | 'stickers' | 'motion' | 'templates'

export interface Performance {
  previewHeight: number
  previewFps: number
  thumbnails: boolean
  waveforms: boolean
}

/** Settings kept between sessions. */
interface Saved {
  theme: 'dark' | 'light'
  profile: Profile
  custom: Performance
  layout: { left: number; right: number; timeline: number; terminal: number; assistant: number }
  welcomeOnStart: boolean
  snapping: boolean
  /** Trims and deletions move later clips to close or make room. */
  ripple: boolean
  /** Replaces the paused preview with the frame the engine draws. */
  exactStills: boolean
  proxies: boolean
  /** Library items as kind:id, such as look:dream. */
  favorites: string[]
  recent: string[]
  /** Presets saved from a clip by the user. */
  myLooks: UserLook[]
}

export interface UserLook {
  id: string
  name: string
  effects: string[]
  props: Record<string, number>
}

interface Ui extends Saved {
  dialog?: DialogName
  library: LibraryTab
  assistantOpen: boolean
  terminalOpen: boolean
  mixerOpen: boolean
  zoom: number // timeline pixels per second
  safeAreas: boolean
  backdrop: string
  resize: (key: keyof Saved['layout'], size: number) => void
}

export const PROFILES: Record<Exclude<Profile, 'custom'>, Performance & { name: string; detail: string }> = {
  low: { name: 'Low hardware', detail: '360p preview at 24 fps, no waveforms. For 8 GB systems.', previewHeight: 360, previewFps: 24, thumbnails: true, waveforms: false },
  balanced: { name: 'Balanced', detail: '540p preview at 30 fps. Recommended for Iris Xe.', previewHeight: 540, previewFps: 30, thumbnails: true, waveforms: true },
  high: { name: 'High performance', detail: '1080p preview at 60 fps. For dedicated graphics.', previewHeight: 1080, previewFps: 60, thumbnails: true, waveforms: true },
}

const STORAGE = 'pkv.ui.v1'
const initial: Saved = {
  theme: 'dark',
  profile: 'balanced',
  custom: { previewHeight: 540, previewFps: 30, thumbnails: true, waveforms: true },
  layout: { left: 330, right: 300, timeline: 300, terminal: 210, assistant: 320 },
  welcomeOnStart: false,
  snapping: true,
  ripple: false,
  exactStills: true,
  proxies: true,
  favorites: [],
  recent: [],
  myLooks: [],
}
const keys = Object.keys(initial) as (keyof Saved)[]

function restore(): Saved {
  try {
    const saved = JSON.parse(localStorage.getItem(STORAGE) ?? '{}') as Partial<Saved>
    return { ...initial, ...saved, layout: { ...initial.layout, ...saved.layout }, custom: { ...initial.custom, ...saved.custom } }
  } catch {
    return initial
  }
}

export const performanceOf = (s: Pick<Saved, 'profile' | 'custom'>): Performance => (s.profile === 'custom' ? s.custom : PROFILES[s.profile])

const saved = restore()

export const useUi = create<Ui>((set) => ({
  ...saved,
  dialog: saved.welcomeOnStart ? 'welcome' : undefined,
  library: 'media',
  assistantOpen: false,
  terminalOpen: false,
  mixerOpen: false,
  zoom: 34,
  safeAreas: false,
  backdrop: '#000000',
  resize: (key, size) => set((s) => ({ layout: { ...s.layout, [key]: size } })),
}))

/** Adjusting one performance value turns the current profile into a custom one. */
export const customize = (patch: Partial<Performance>) =>
  useUi.setState((s) => {
    const { previewHeight, previewFps, thumbnails, waveforms } = performanceOf(s)
    return { profile: 'custom', custom: { previewHeight, previewFps, thumbnails, waveforms, ...patch } }
  })

export const openDialog = (dialog: DialogName) => useUi.setState({ dialog })

const applyTheme = (t: string) => document.documentElement.setAttribute('data-theme', t)
applyTheme(saved.theme)
useUi.subscribe((s, before) => {
  if (s.theme !== before.theme) applyTheme(s.theme)
  if (keys.some((k) => s[k] !== before[k])) {
    try {
      localStorage.setItem(STORAGE, JSON.stringify(Object.fromEntries(keys.map((k) => [k, s[k]]))))
    } catch {
      // Preferences are optional.
    }
  }
})

export const toggleFavorite = (key: string) =>
  useUi.setState((s) => ({ favorites: s.favorites.includes(key) ? s.favorites.filter((k) => k !== key) : [...s.favorites, key] }))

/** Remembers the last twelve library items used. */
export const markUsed = (key: string) => useUi.setState((s) => ({ recent: [key, ...s.recent.filter((k) => k !== key)].slice(0, 12) }))
