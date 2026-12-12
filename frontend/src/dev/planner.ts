// Development adapter for the assistant panel: fixed keyword rules, not an AI model.
// It produces real editing operations, and says plainly what it cannot do.
import { COLOR_PROPS, FILTERS, MOTION_PRESETS, presetClip, TRANSITIONS } from '@/model/catalog'
import { newId } from '@/model/ops'
import { endOf, projectEnd } from '@/model/time'
import type { Operation, Project } from '@/model/types'

export interface PlanStep {
  label: string
  ops: Operation[]
}
export interface Plan {
  prompt: string
  steps: PlanStep[]
  unavailable: string[]
}

export const EXAMPLES = [
  'Create a cinematic tourism advertisement',
  'Add flash transitions and motion blur',
  'Automatically generate captions',
  'Add cinematic speed ramps',
  'Synchronize clips with music',
  'Create a professional intro and outro',
]

export function planRequest(prompt: string, project: Project): Plan {
  const text = prompt.toLowerCase()
  const has = (...words: string[]) => words.some((w) => text.includes(w))
  const steps: PlanStep[] = []
  const unavailable: string[] = []
  const main = project.tracks.find((t) => t.kind === 'video' && !t.locked && t.clips.length)
  const clips = main?.clips ?? []
  const advert = has('tourism', 'advert', 'commercial', 'promo', 'trailer')

  const cuts = clips.filter((c, i) => i > 0 && endOf(clips[i - 1]) === c.startUs)
  const named = TRANSITIONS.find((t) => has(t.name.toLowerCase())) ?? (has('flash') ? TRANSITIONS.find((t) => t.id === 'flash') : undefined)
  if (has('transition', 'flash', 'dissolve') || advert) {
    const type = named ?? TRANSITIONS[0]
    if (cuts.length) {
      steps.push({
        label: `Add ${type.name.toLowerCase()} to ${cuts.length} cuts`,
        ops: cuts.map((c) => ({ op: 'clip.update', params: { clipId: c.id, transition: { type: type.id, durationUs: 5e5 } } })),
      })
    } else unavailable.push('Transitions: there are no adjoining video clips')
  }

  if (has('cinematic look', 'grade', 'color', 'colour') || advert) {
    const props = { ...Object.fromEntries(COLOR_PROPS.map((k) => [k, 0])), ...FILTERS[1].props }
    const layer = project.tracks.find((t) => t.kind === 'adjustment' && !t.locked && t.clips.length)?.clips[0]
    if (layer) steps.push({ label: 'Set the adjustment layer to teal and orange', ops: [{ op: 'clip.update', params: { clipId: layer.id, props } }] })
    else if (projectEnd(project)) {
      const trackId = newId('track')
      steps.push({
        label: 'Add a teal and orange adjustment layer',
        ops: [
          { op: 'track.add', params: { id: trackId, kind: 'adjustment', name: 'Grade' } },
          { op: 'clip.insert', params: { trackId, clip: { name: 'Teal and orange', startUs: 0, durationUs: projectEnd(project), sourceStartUs: 0, props, effects: ['vignette'] } } },
        ],
      })
    }
  }

  if (has('camera', 'push in', 'zoom') || advert) {
    const still = clips.filter((c) => !c.keys?.scale && c.props?.scale === undefined)
    if (still.length) {
      steps.push({
        label: `Add a slow push-in to ${still.length} clips`,
        ops: still.map((c) => ({ op: 'clip.update', params: { clipId: c.id, keys: { ...c.keys, scale: [{ atUs: 0, value: 100 }, { atUs: c.durationUs, value: 112 }] } } })),
      })
    }
  }

  const intro = has('intro', 'opening', 'title') || advert
  const outro = has('outro', 'ending', 'call to action') || advert
  const end = projectEnd(project)
  if ((intro || outro) && end >= 2e6) {
    const trackId = newId('track')
    const ops: Operation[] = [{ op: 'track.add', params: { id: trackId, kind: 'text', name: 'Intro and outro' } }]
    const length = Math.min(4e6, end / 2)
    const add = (preset: (typeof MOTION_PRESETS)[number], startUs: number, content: string) =>
      ops.push({ op: 'clip.insert', params: { trackId, clip: { ...presetClip(preset), name: content, startUs, durationUs: length, text: { ...preset.text, content } } } })
    if (intro) add(MOTION_PRESETS[0], 0, project.name.toUpperCase())
    if (outro) add(MOTION_PRESETS[4], end - length, 'Book your journey')
    steps.push({ label: [intro && 'Add an opening title', outro && 'Add a closing call to action'].filter(Boolean).join(' and ').replace('and Add', 'and add'), ops })
  }

  if (has('motion blur')) unavailable.push('Motion blur: needs the native render engine')
  if (has('caption', 'subtitle', 'transcri')) unavailable.push('Automatic captions: need the speech recognition worker')
  if (has('speed ramp', 'ramps')) unavailable.push('Speed ramps: need the native render engine. Constant speed works in the Speed tab')
  if (has('sync', 'beat', 'rhythm')) unavailable.push('Beat matching: needs the audio analysis worker')
  if (!steps.length && !unavailable.length) unavailable.push('The built-in rules do not recognise this request. Try one of the examples')
  return { prompt, steps, unavailable }
}
