// Operations on the in-browser project. Core operation names and parameters match
// internal/edit in Go; the Go core remains the authority for saved projects.
import { EFFECTS, TRANSITIONS } from './catalog'
import { defaults, type Asset, type Clip, type Keyframe, type NumericProp, type Project, type Rational, type Track } from './types'
import { endOf, findClip, snapFrame, speedOf } from './time'

export class EditError extends Error {}

type Params = Record<string, any>

export const newId = (prefix: string) => `${prefix}-${crypto.getRandomValues(new Uint32Array(2)).reduce((s, n) => s + n.toString(16).padStart(8, '0'), '').slice(0, 12)}`

const fail = (message: string): never => {
  throw new EditError(message)
}

const clone = (p: Project): Project => ({
  ...p,
  settings: { ...p.settings },
  assets: [...p.assets],
  tracks: p.tracks.map((t) => ({ ...t, clips: t.clips.map((c) => ({ ...c })) })),
})

/** Applies all operations, or throws and leaves the input untouched. */
export function applyOps(project: Project, ops: { op: string; params?: Params }[]): Project {
  const p = clone(project)
  for (const { op, params } of ops) {
    const run = handlers[op] ?? fail(`unknown operation "${op}"`)
    run(p, params ?? {})
  }
  p.revision++
  return p
}

function track(p: Project, id: string, editable = true): Track {
  const t = p.tracks.find((t) => t.id === id) ?? fail(`track "${id}" does not exist`)
  if (editable && t.locked) fail(`track "${t.name || id}" is locked`)
  return t
}

function clipRef(p: Project, id: string) {
  const found = findClip(p, id) ?? fail(`clip "${id}" does not exist`)
  if (found.track.locked) fail(`track "${found.track.name || found.track.id}" is locked`)
  return found
}

const assetOf = (p: Project, c: Clip) => p.assets.find((a) => a.id === c.assetId)
const timed = (a?: Asset) => a?.kind === 'video' || a?.kind === 'audio'

function check(p: Project, t: Track, c: Clip) {
  const a = assetOf(p, c)
  if (!(c.durationUs > 0) || c.startUs < 0 || c.sourceStartUs < 0) fail('the clip would have an invalid time range')
  if (a && timed(a) && c.sourceStartUs + Math.floor(c.durationUs * speedOf(c)) > a.durationUs + 1) fail('the clip has no more source media')
  for (const o of t.clips) {
    if (o.id !== c.id && o.startUs < endOf(c) && c.startUs < endOf(o)) fail(`the clip would overlap "${o.name ?? o.id}"`)
  }
  t.clips.sort((a, b) => a.startUs - b.startUs)
}

const snap = (p: Project, t: Track, us: number) => (t.kind === 'audio' ? Math.round(us) : snapFrame(p.settings, us))

/** Snaps an end to a frame, dropping to the previous one at the end of the source. */
function snapEnd(p: Project, t: Track, c: Clip, end: number) {
  const a = assetOf(p, c)
  let snapped = snap(p, t, end)
  if (a && timed(a) && c.sourceStartUs + (snapped - c.startUs) * speedOf(c) > a.durationUs) {
    const frame = (p.settings.fps.den * 1e6) / p.settings.fps.num
    snapped = t.kind === 'audio' ? Math.floor(end) : snap(p, t, end - frame / 2 - 1)
  }
  return snapped - c.startUs
}

function ripple(t: Track, from: number, delta: number, except?: string) {
  for (const c of t.clips) if (c.id !== except && c.startUs >= from) c.startUs += delta
}

const accepts = (t: Track, a: Asset) => (t.kind === 'audio' ? a.kind === 'audio' || !!a.hasAudio : t.kind === 'video' && a.kind !== 'audio')

const handlers: Record<string, (p: Project, v: Params) => void> = {
  'settings.update': (p, v) => void Object.assign(p.settings, v),
  'media.remove': (p, v) => {
    if (p.tracks.some((t) => t.clips.some((c) => c.assetId === v.assetId))) fail('this media is used on the timeline')
    p.assets = p.assets.filter((a) => a.id !== v.assetId)
  },
  'track.add': (p, v) => {
    if (!['video', 'audio', 'text', 'caption', 'adjustment'].includes(v.kind)) fail(`unknown track kind "${v.kind}"`)
    const id = v.id || newId('track')
    if (p.tracks.some((t) => t.id === id)) fail(`duplicate track ID "${id}"`)
    p.tracks.splice(v.index ?? p.tracks.length, 0, { id, kind: v.kind, name: v.name ?? '', clips: [] })
  },
  'track.update': (p, { trackId, ...v }) => void Object.assign(track(p, trackId, false), v),
  'track.move': (p, v) => {
    const t = track(p, v.trackId, false)
    p.tracks = p.tracks.filter((o) => o !== t)
    p.tracks.splice(v.index, 0, t)
  },
  'track.delete': (p, v) => {
    const t = track(p, v.trackId)
    p.tracks = p.tracks.filter((o) => o !== t)
  },
  'clip.add': (p, v) => {
    const t = track(p, v.trackId)
    const a = p.assets.find((a) => a.id === v.assetId) ?? fail(`asset "${v.assetId}" does not exist`)
    if (!accepts(t, a)) fail(`${a.kind} media cannot be placed on this ${t.kind} track`)
    const startUs = snap(p, t, v.startUs ?? Math.max(0, ...t.clips.map(endOf)))
    const sourceStartUs = v.sourceStartUs ?? 0
    const c: Clip = { id: v.id || newId('clip'), assetId: a.id, name: a.name, startUs, sourceStartUs, durationUs: 0 }
    c.durationUs = snapEnd(p, t, c, startUs + (v.durationUs ?? (timed(a) ? a.durationUs - sourceStartUs : 5e6)))
    insert(p, t, c)
  },
  'clip.insert': (p, v) => {
    const t = track(p, v.trackId)
    const c = { sourceStartUs: 0, ...v.clip, id: v.clip.id || newId('clip') } as Clip
    c.startUs = snap(p, t, c.startUs)
    c.durationUs = snapEnd(p, t, c, c.startUs + c.durationUs)
    insert(p, t, c)
  },
  'clip.update': (p, { clipId, props, ...rest }) => {
    const { clip } = clipRef(p, clipId)
    if (rest.transition?.type === 'none') rest.transition = undefined
    if (rest.mask !== undefined) {
      props = { ...props, mask: rest.mask }
      delete rest.mask
    }
    Object.assign(clip, rest)
    if (props) clip.props = { ...clip.props, ...props }
  },
  'text.add': (p, { id, trackId, startUs = 0, durationUs = 4e6, x, y, ...style }) => {
    const t = track(p, trackId)
    if (t.kind !== 'text' && t.kind !== 'caption') fail('text needs a text or caption track')
    const caption = t.kind === 'caption'
    const text = { size: caption ? 4.6 : 9, weight: caption ? 500 : 600, color: '#ffffff', align: 'center', letterSpacing: 0, animation: 'none', background: caption, ...style }
    handlers['clip.insert'](p, { trackId, clip: { id, startUs, durationUs, text, props: { x: x ?? 0, y: y ?? (caption ? 39 : 0) } } })
  },
  'effect.apply': (p, v) => {
    const { clip } = clipRef(p, v.clipId)
    if (!EFFECTS.some((e) => e.id === v.effect)) fail(`unknown effect "${v.effect}"`)
    clip.effects = [...(clip.effects ?? []).filter((e) => e !== v.effect), v.effect]
  },
  'effect.remove': (p, v) => {
    const { clip } = clipRef(p, v.clipId)
    clip.effects = clip.effects?.filter((e) => e !== v.effect)
  },
  'transition.add': (p, v) => {
    const { clip } = clipRef(p, v.clipId)
    if (!TRANSITIONS.some((t) => t.id === v.type)) fail(`unknown transition "${v.type}"`)
    clip.transition = { type: v.type, durationUs: v.durationUs || 6e5 }
  },
  'transition.remove': (p, v) => void (clipRef(p, v.clipId).clip.transition = undefined),
  'keyframe.add': (p, v) => {
    const { clip } = clipRef(p, v.clipId)
    const name = v.property as NumericProp
    if (!(name in defaults) || v.property === 'mask') fail(`unknown property "${name}"`)
    const key: Keyframe = { atUs: v.atUs, value: v.value, ...(v.ease && { ease: v.ease }) }
    clip.keys = { ...clip.keys, [name]: [...(clip.keys?.[name] ?? []).filter((k) => k.atUs !== v.atUs), key].sort((a, b) => a.atUs - b.atUs) }
  },
  'keyframe.remove': (p, v) => {
    const { clip } = clipRef(p, v.clipId)
    const name = v.property as NumericProp
    const { [name]: old = [], ...rest } = clip.keys ?? {}
    const left = v.atUs === undefined ? [] : old.filter((k) => k.atUs !== v.atUs)
    clip.keys = left.length ? { ...rest, [name]: left } : rest
  },
  'clip.move': (p, v) => {
    const { track: from, clip } = clipRef(p, v.clipId)
    const to = v.trackId ? track(p, v.trackId) : from
    if (to !== from) {
      const a = assetOf(p, clip)
      if (a ? !accepts(to, a) : to.kind !== from.kind) fail(`this clip cannot be placed on a ${to.kind} track`)
      from.clips = from.clips.filter((c) => c !== clip)
      to.clips.push(clip)
    }
    clip.startUs = snap(p, to, v.startUs ?? clip.startUs)
    clip.durationUs = snapEnd(p, to, clip, clip.startUs + clip.durationUs)
    check(p, to, clip)
  },
  'clip.trim': (p, v) => {
    const { track: t, clip } = clipRef(p, v.clipId)
    const oldEnd = endOf(clip)
    if (v.edge === 'end') clip.durationUs = snapEnd(p, t, clip, v.toUs)
    else if (v.edge === 'start') {
      const to = snap(p, t, v.toUs)
      const shift = to - clip.startUs
      clip.sourceStartUs += Math.floor(shift * speedOf(clip))
      if (!timed(assetOf(p, clip))) clip.sourceStartUs = 0
      clip.keys = shiftKeys(clip.keys, -shift)
      if (!v.ripple) clip.startUs = to
      clip.durationUs = oldEnd - to
    } else fail('edge must be start or end')
    if (v.ripple) ripple(t, oldEnd, endOf(clip) - oldEnd, clip.id)
    check(p, t, clip)
  },
  'clip.split': (p, v) => {
    const { track: t, clip } = clipRef(p, v.clipId)
    const at = snap(p, t, v.atUs)
    if (at <= clip.startUs || at >= endOf(clip)) fail('the playhead is not inside the clip')
    const offset = at - clip.startUs
    const right: Clip = {
      ...clip, id: v.newId || newId('clip'), startUs: at, durationUs: clip.durationUs - offset,
      sourceStartUs: clip.sourceStartUs + Math.floor(offset * speedOf(clip)), transition: undefined, keys: shiftKeys(clip.keys, -offset),
    }
    clip.durationUs = offset
    insert(p, t, right)
  },
  'clip.slip': (p, v) => {
    const { track: t, clip } = clipRef(p, v.clipId)
    clip.sourceStartUs = v.sourceStartUs
    check(p, t, clip)
  },
  'clip.speed': (p, v) => {
    const { track: t, clip } = clipRef(p, v.clipId)
    const speed = v.speed as Rational
    const ratio = speed?.num / speed?.den
    if (!(ratio >= 0.01 && ratio <= 100)) fail('speed must be between 1/100 and 100')
    if (!timed(assetOf(p, clip))) fail('only video and audio clips have a speed')
    const oldEnd = endOf(clip)
    const source = clip.durationUs * speedOf(clip)
    clip.speed = ratio === 1 ? undefined : speed
    clip.durationUs = snapEnd(p, t, clip, clip.startUs + source / ratio)
    if (v.ripple) ripple(t, oldEnd, endOf(clip) - oldEnd, clip.id)
    check(p, t, clip)
  },
  'clip.delete': (p, v) => {
    const { track: t, clip } = clipRef(p, v.clipId)
    t.clips = t.clips.filter((c) => c !== clip)
    if (v.ripple) ripple(t, endOf(clip), -clip.durationUs)
  },
}

const shiftKeys = (keys: Clip['keys'], by: number) =>
  keys && (Object.fromEntries(Object.entries(keys).map(([k, list]) => [k, list.map((f) => ({ ...f, atUs: f.atUs + by }))])) as Clip['keys'])

function insert(p: Project, t: Track, c: Clip) {
  if (findClip(p, c.id)) fail(`duplicate clip ID "${c.id}"`)
  t.clips.push(c)
  check(p, t, c)
}
