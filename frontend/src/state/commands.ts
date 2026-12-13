// User commands shared by menus, buttons, shortcuts and context menus.
import { COLOR_PROPS, FILTERS, presetClip, transitionName, type Look, type TextPreset } from '@/model/catalog'
import { newId } from '@/model/ops'
import { endOf, findClip, fit } from '@/model/time'
import type { Clip, Operation, Project, Track, TrackKind } from '@/model/types'
import { useEditor } from './editor'
import { transport } from './transport'
import { markUsed, useUi, type UserLook } from './ui'

const editor = () => useEditor.getState()

export const selectedClips = (p: Project, ids: string[]) =>
  ids.map((id) => findClip(p, id)).filter((f) => !!f)

/** Selected clips, or an explanation when nothing usable is selected. */
function need(filter: (c: Clip, t: Track) => boolean, message: string) {
  const { project, selection, notify } = editor()
  const found = selectedClips(project, selection).filter((f) => filter(f.clip, f.track))
  if (!found.length) notify(message, true)
  return found
}

export function splitAtPlayhead() {
  const { project, selection, run, notify } = editor()
  const at = transport.timeUs
  const inside = project.tracks.flatMap((t) => (t.locked ? [] : t.clips.filter((c) => c.startUs < at && at < endOf(c))))
  const chosen = inside.filter((c) => selection.includes(c.id))
  const targets = chosen.length ? chosen : inside
  if (!targets.length) return notify('Move the playhead over a clip to split it', true)
  void run(targets.map((c) => ({ op: 'clip.split', params: { clipId: c.id, atUs: at, newId: newId('clip') } })), targets.length > 1 ? `Split ${targets.length} clips` : 'Split clip')
}

/** Holds the frame under the playhead in the selected clip, or in the topmost one. */
export async function freezeAtPlayhead() {
  const { project, selection, run, notify, select } = editor()
  const at = transport.timeUs
  const under = project.tracks.flatMap((t) => (t.kind !== 'video' || t.locked || t.hidden ? [] : t.clips.filter((c) => c.startUs <= at && at < endOf(c) && !c.freeze)))
  const clip = under.find((c) => selection.includes(c.id)) ?? under.at(-1)
  if (!clip) return notify('Move the playhead over a video clip first', true)
  const id = newId('clip')
  if (await run([{ op: 'clip.freeze', params: { clipId: clip.id, atUs: at, newId: id } }], 'Freeze frame')) select([id])
}

export const groupSelected = () => void editor().run([{ op: 'clip.group', params: { clipIds: editor().selection } }], 'Group clips')
export function ungroupSelected() {
  const { project, selection, run } = editor()
  const first = new Map(selectedClips(project, selection).filter((f) => f.clip.group).map((f) => [f.clip.group, f.clip.id]))
  if (first.size) void run([...first.values()].map((clipId) => ({ op: 'clip.ungroup', params: { clipId } })), 'Ungroup clips')
}
export const addMarker = () => void editor().run([{ op: 'marker.add', params: { timeUs: transport.timeUs } }], 'Add marker')
export const clearMarkers = () => void editor().run([{ op: 'marker.delete', params: {} }], 'Delete all markers')
/** Runs one operation on every selected clip that has sound. */
export const onSound = (op: 'clip.detach' | 'clip.normalize' | 'marker.beats', label: string) => {
  const { project } = editor()
  const found = need((c) => !!project.assets.find((a) => a.id === c.assetId)?.hasAudio, 'Select a clip with sound first')
  if (found.length) void editor().run(found.map(({ clip }) => ({ op, params: { clipId: clip.id } })), label)
}

export function importCaptions() {
  const input = document.createElement('input')
  input.type = 'file'
  input.accept = '.srt,.vtt'
  input.onchange = async () => {
    const file = input.files?.[0]
    if (!file) return
    const track = editor().project.tracks.find((t) => t.kind === 'caption' && !t.locked && !t.clips.length)
    await editor().run([{ op: 'captions.import', params: { content: await file.text(), ...(track && { trackId: track.id }) } }], `Import ${file.name}`)
  }
  input.click()
}

export function deleteSelected(ripple = useUi.getState().ripple) {
  const { selection, run } = editor()
  if (selection.length) void run(selection.map((clipId) => ({ op: 'clip.delete', params: { clipId, ripple } })), ripple ? 'Ripple delete' : 'Delete clip')
}

export function trimToPlayhead(edge: 'start' | 'end') {
  const found = need((c) => c.startUs < transport.timeUs && transport.timeUs < endOf(c), 'Select a clip under the playhead first')
  if (found.length) void editor().run(found.map(({ clip }) => ({ op: 'clip.trim', params: { clipId: clip.id, edge, toUs: transport.timeUs, ripple: useUi.getState().ripple } })), `Trim ${edge}`)
}

let clipboard: { clip: Clip; kind: TrackKind; trackId: string }[] = []

export function copySelected() {
  const { project, selection } = editor()
  const found = selectedClips(project, selection)
  if (found.length) clipboard = found.map(({ clip, track }) => ({ clip, kind: track.kind, trackId: track.id }))
}

export async function paste(at = transport.timeUs) {
  const { project, run, select, notify } = editor()
  if (!clipboard.length) return notify('Copy a clip first', true)
  const first = Math.min(...clipboard.map((c) => c.clip.startUs))
  const working = structuredClone(project.tracks)
  const ids: string[] = []
  const ops: Operation[] = []
  for (const item of clipboard) {
    const track = working.find((t) => t.id === item.trackId && !t.locked) ?? working.find((t) => t.kind === item.kind && !t.locked)
    if (!track) return notify(`There is no unlocked ${item.kind} track to paste into`, true)
    const id = newId('clip')
    const startUs = fit(track, item.clip.durationUs, at + item.clip.startUs - first)
    track.clips.push({ ...item.clip, id, startUs })
    ids.push(id)
    ops.push({ op: 'clip.insert', params: { trackId: track.id, clip: { ...item.clip, id, startUs } } })
  }
  if (await run(ops, 'Paste')) select(ids)
}

export async function duplicateSelected() {
  const { project, selection } = editor()
  const found = selectedClips(project, selection)
  if (!found.length) return
  copySelected()
  await paste(Math.max(...found.map((f) => endOf(f.clip))))
}

/** Finds an unlocked track of a kind, or plans a new one. */
function trackFor(kind: TrackKind, preferred?: string): { track: Track; ops: Operation[] } {
  const { project } = editor()
  const usable = project.tracks.filter((t) => t.kind === kind && !t.locked)
  const track = usable.find((t) => t.id === preferred) ?? usable[0]
  if (track) return { track, ops: [] }
  const id = newId('track')
  const name = { video: 'Video', audio: 'Audio', text: 'Titles', caption: 'Captions', adjustment: 'Adjustment' }[kind]
  return { track: { id, kind, name, clips: [] }, ops: [{ op: 'track.add', params: { id, kind, name } }] }
}

export async function addAsset(assetId: string, at = transport.timeUs, trackId?: string) {
  const { project, run, select } = editor()
  const asset = project.assets.find((a) => a.id === assetId)
  if (!asset) return
  const onAudio = project.tracks.find((t) => t.id === trackId)?.kind === 'audio' && asset.hasAudio
  const { track, ops } = trackFor(asset.kind === 'audio' || onAudio ? 'audio' : 'video', trackId)
  const durationUs = asset.kind === 'image' ? 5e6 : asset.durationUs
  const id = newId('clip')
  if (await run([...ops, { op: 'clip.add', params: { id, trackId: track.id, assetId, startUs: fit(track, durationUs, at) } }], `Add ${asset.name}`)) select([id])
}

export async function addClip(kind: 'text' | 'caption' | 'adjustment', clip: Omit<Clip, 'id' | 'startUs'>, at = transport.timeUs, trackId?: string) {
  const { run, select } = editor()
  const { track, ops } = trackFor(kind, trackId)
  const id = newId('clip')
  const startUs = fit(track, clip.durationUs, at)
  if (await run([...ops, { op: 'clip.insert', params: { trackId: track.id, clip: { ...clip, id, startUs } } }], `Add ${clip.name ?? kind}`)) select([id])
}

export const addText = (preset: TextPreset, at?: number, trackId?: string) => addClip('text', presetClip(preset), at, trackId)
export const addCaption = (content = 'New caption', at?: number) =>
  addClip('caption', {
    name: 'Caption', durationUs: 2.5e6, sourceStartUs: 0, props: { y: 39 },
    text: { content, size: 4.6, weight: 500, color: '#ffffff', align: 'center', letterSpacing: 0, background: true, animation: 'none' },
  }, at)
export const addAdjustment = (at?: number) => addClip('adjustment', { name: 'Adjustment', durationUs: 5e6, sourceStartUs: 0 }, at)

const update = (found: { clip: Clip }[], label: string, change: (c: Clip) => Record<string, unknown>) =>
  found.length ? editor().run(found.map(({ clip }) => ({ op: 'clip.update', params: { clipId: clip.id, ...change(clip) } })), label) : undefined

export const applyTransition = (type: string | undefined, clipId?: string) =>
  (type && markUsed(`transition:${type}`), update(
    clipId ? selectedClips(editor().project, [clipId]) : need((c, t) => t.kind === 'video' && !!c.assetId, 'Select a video clip first. The transition starts that clip.'),
    type ? `Add ${transitionName(type)}` : 'Remove transition',
    (c) => ({ transition: type ? { type, durationUs: c.transition?.durationUs ?? 6e5 } : undefined }),
  ))

export const toggleEffect = (id: string, name: string) =>
  (markUsed(`effect:${id}`), update(need((_, t) => t.kind === 'video' || t.kind === 'adjustment', 'Select a video or adjustment clip first'), name, (c) => ({
    effects: c.effects?.includes(id) ? c.effects.filter((e) => e !== id) : [...(c.effects ?? []), id],
  })))

export const applyFilter = (f: (typeof FILTERS)[number]) =>
  (markUsed(`filter:${f.id}`), update(need((_, t) => t.kind === 'video' || t.kind === 'adjustment', 'Select a video or adjustment clip first'), f.name, () => ({
    props: { ...Object.fromEntries(COLOR_PROPS.map((k) => [k, 0])), ...f.props },
  })))

export const applyLook = (look: Look) => {
  const found = need((_, t) => t.kind !== 'audio', 'Select a video or text clip first')
  if (!found.length) return
  markUsed(`look:${look.id}`)
  void editor().run(found.map(({ clip }) => ({ op: 'look.apply', params: { clipId: clip.id, look: look.id } })), look.name)
}

/** A user's own preset sets the effects and adjustments saved from a clip. */
export const applyMyLook = (look: UserLook) => {
  markUsed(`mine:${look.id}`)
  return update(need((_, t) => t.kind === 'video' || t.kind === 'adjustment', 'Select a video or adjustment clip first'), look.name, (c) => ({
    effects: [...new Set([...(c.effects ?? []), ...look.effects])],
    props: look.props,
  }))
}

/** Saves the selected clip's effects, colour and effect strengths as a preset. */
export function saveMyLook(name: string) {
  const [found] = need((_, t) => t.kind === 'video' || t.kind === 'adjustment', 'Select the clip whose look you want to keep')
  if (!found) return
  const keep = (k: string) => (COLOR_PROPS as readonly string[]).includes(k) || k.startsWith('fx')
  const props = Object.fromEntries(Object.entries(found.clip.props ?? {}).filter(([k, v]) => keep(k) && typeof v === 'number')) as Record<string, number>
  const look: UserLook = { id: crypto.randomUUID().slice(0, 8), name: name.trim().slice(0, 40) || 'My look', effects: found.clip.effects ?? [], props }
  if (!look.effects.length && !Object.keys(props).length) return void editor().notify('That clip has no effects or colour changes to keep.', true)
  useUi.setState((s) => ({ myLooks: [...s.myLooks, look].slice(-60) }))
  editor().notify(`Saved "${look.name}" in My presets.`)
}

export async function pickFiles() {
  const input = document.createElement('input')
  input.type = 'file'
  input.multiple = true
  input.accept = 'video/*,audio/*,image/*'
  input.onchange = () => void editor().importFiles(input.files ?? [])
  input.click()
}
