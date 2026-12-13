import type { Clip, Keyframe, Project, RampPoint, Props, NumericProp, Rational, Settings, Track } from './types'
import { defaults } from './types'

export const SECOND = 1_000_000

export const endOf = (c: Clip) => c.startUs + c.durationUs
export const speedOf = (c: Clip) => (c.speed ? c.speed.num / c.speed.den : 1)

const rampSpeed = (points: RampPoint[], u: number) => {
  let last = points[0]
  for (const p of points) {
    if (u <= p.at) return p === last ? p.speed : last.speed + ((p.speed - last.speed) * (u - last.at)) / (p.at - last.at)
    last = p
  }
  return last.speed
}
/** The distance covered from 0 to u at the relative speeds. */
const rampArea = (points: RampPoint[], u: number) => {
  let [area, at, speed] = [0, 0, points[0].speed]
  for (const p of points) {
    if (u <= p.at) break
    area += ((p.at - at) * (speed + p.speed)) / 2
    ;[at, speed] = [p.at, p.speed]
  }
  return area + ((u - at) * (speed + rampSpeed(points, u))) / 2
}

/** Source media a clip uses, in microseconds. */
export const sourceSpan = (c: Clip) => (c.freeze ? 0 : Math.floor(c.durationUs * speedOf(c)))
const played = (c: Clip, us: number) =>
  c.freeze ? 0 : c.ramp?.length ? (sourceSpan(c) * rampArea(c.ramp, us / c.durationUs)) / rampArea(c.ramp, 1) : us * speedOf(c)
/** The source position shown at a time after the clip start. */
export const sourceTime = (c: Clip, us: number) => Math.max(0, c.reverse ? c.sourceStartUs + sourceSpan(c) - 1 - played(c, us) : c.sourceStartUs + played(c, us))
/** The speed at that moment. */
export const speedAt = (c: Clip, us: number) => (c.ramp?.length ? (speedOf(c) * rampSpeed(c.ramp, us / c.durationUs)) / rampArea(c.ramp, 1) : speedOf(c))

/** Cuts a clip in two parts that play exactly what it played, as the core does. */
export function cutAt(c: Clip, us: number): [Clip, Clip] {
  const left: Clip = { ...c, durationUs: us }
  const right: Clip = { ...c, startUs: c.startUs + us, durationUs: c.durationUs - us }
  const total = sourceSpan(c)
  const done = Math.floor(played(c, us))
  if (c.ramp?.length && done > 0 && done < total) {
    const u = us / c.durationUs
    const at = (x: number) => rampSpeed(c.ramp!, x)
    left.ramp = [{ at: 0, speed: at(0) }, ...c.ramp.filter((p) => p.at > 0 && p.at < u - 1e-9).map((p) => ({ at: p.at / u, speed: p.speed })), { at: 1, speed: at(u) }]
    right.ramp = [{ at: 0, speed: at(u) }, ...c.ramp.filter((p) => p.at > u + 1e-9 && p.at < 1).map((p) => ({ at: (p.at - u) / (1 - u), speed: p.speed })), { at: 1, speed: at(1) }]
    left.speed = { num: done, den: left.durationUs }
    right.speed = { num: total - done, den: right.durationUs }
  }
  if (!c.assetId) return [left, right]
  if (c.reverse) left.sourceStartUs = c.sourceStartUs + total - sourceSpan(left)
  else right.sourceStartUs = c.sourceStartUs + done
  return [left, right]
}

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

/** Eased progress between two keyframes. */
export function eased(ease: Keyframe['ease'], t: number) {
  if (!ease) return t * t * (3 - 2 * t)
  if (ease === 'hold') return 0
  if (ease === 'linear') return t
  if (ease === 'in') return t * t
  if (ease === 'out') return t * (2 - t)
  const v = bezierOf(ease)
  const at = (a: number, b: number, s: number) => s * (3 * (1 - s) * ((1 - s) * a + s * b) + s * s)
  let [lo, hi] = [0, 1]
  for (let i = 0; i < 30; i++) {
    const mid = (lo + hi) / 2
    if (at(v[0], v[2], mid) < t) lo = mid
    else hi = mid
  }
  return at(v[1], v[3], lo)
}
export const bezierOf = (ease: string) => ease.slice(13, -1).split(',').map(Number)

export function propAt(c: Clip, prop: NumericProp, localUs: number): number {
  const keys = c.keys?.[prop]
  if (!keys?.length) return c.props?.[prop] ?? defaults[prop]
  if (localUs <= keys[0].atUs) return keys[0].value
  for (let i = 1; i < keys.length; i++) {
    const [a, b] = [keys[i - 1], keys[i]]
    if (localUs < b.atUs) {
      const t = (localUs - a.atUs) / (b.atUs - a.atUs)
      return a.value + (b.value - a.value) * eased(a.ease, t)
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
