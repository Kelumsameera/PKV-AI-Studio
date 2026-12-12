import type { Clip, Project, Props, NumericProp, Rational, Settings, Track } from './types'
import { defaults } from './types'

export const SECOND = 1_000_000

export const endOf = (c: Clip) => c.startUs + c.durationUs
export const speedOf = (c: Clip) => (c.speed ? c.speed.num / c.speed.den : 1)

/** Same rule as the core: frame n starts at n/fps rounded to a microsecond. */
export const frameTime = (s: Settings, n: number) => Math.round((n * s.fps.den * SECOND) / s.fps.num)
export const frameAt = (s: Settings, us: number) => {
  const n = Math.floor((us * s.fps.num) / (s.fps.den * SECOND))
  return frameTime(s, n + 1) <= us ? n + 1 : n
}
export const snapFrame = (s: Settings, us: number) => frameTime(s, Math.round((us * s.fps.num) / (s.fps.den * SECOND)))

export const projectEnd = (p: Project) => p.tracks.reduce((m, t) => t.clips.reduce((n, c) => Math.max(n, endOf(c)), m), 0)

const pad = (n: number) => String(n).padStart(2, '0')

export function timecode(s: Settings, us: number) {
  const base = Math.round(s.fps.num / s.fps.den)
  const frames = frameAt(s, Math.max(0, us))
  const secs = Math.floor(frames / base)
  return `${pad(Math.floor(secs / 3600))}:${pad(Math.floor(secs / 60) % 60)}:${pad(secs % 60)}:${pad(frames % base)}`
}

export const shortTime = (us: number) => {
  const s = Math.round(us / SECOND)
  return `${pad(Math.floor(s / 60))}:${pad(s % 60)}`
}

export function toRational(value: number): Rational {
  let [a, b] = [Math.max(1, Math.round(value * 100)), 100]
  const [num, den] = [a, b]
  while (b) [a, b] = [b, a % b]
  return { num: num / a, den: den / a }
}

export const fpsLabel = (r: Rational) => String(Math.round((r.num / r.den) * 1000) / 1000)

export function propAt(c: Clip, prop: NumericProp, localUs: number): number {
  const keys = c.keys?.[prop]
  if (!keys?.length) return c.props?.[prop] ?? defaults[prop]
  if (localUs <= keys[0].atUs) return keys[0].value
  for (let i = 1; i < keys.length; i++) {
    const [a, b] = [keys[i - 1], keys[i]]
    if (localUs < b.atUs) {
      const t = (localUs - a.atUs) / (b.atUs - a.atUs)
      const eased = a.ease === 'hold' ? 0 : a.ease === 'linear' ? t : a.ease === 'in' ? t * t : a.ease === 'out' ? t * (2 - t) : t * t * (3 - 2 * t)
      return a.value + (b.value - a.value) * eased
    }
  }
  return keys[keys.length - 1].value
}

export const propsOf = (c: Clip): Props => ({ ...defaults, ...c.props })

export function findClip(p: Project, id: string): { track: Track; clip: Clip } | undefined {
  for (const track of p.tracks) {
    const clip = track.clips.find((c) => c.id === id)
    if (clip) return { track, clip }
  }
}

/** The position nearest to want where a clip fits without overlapping others. */
export function fit(track: Track, durationUs: number, want: number, ignore?: string): number {
  const others = track.clips.filter((c) => c.id !== ignore).sort((a, b) => a.startUs - b.startUs)
  let best = Infinity
  let free = 0
  const consider = (from: number, to: number) => {
    if (to - from < durationUs) return
    const at = Math.min(Math.max(want, from), to - durationUs)
    if (Math.abs(at - want) < Math.abs(best - want)) best = at
  }
  for (const c of others) {
    consider(free, c.startUs)
    free = Math.max(free, endOf(c))
  }
  consider(free, Number.MAX_SAFE_INTEGER)
  return best
}
