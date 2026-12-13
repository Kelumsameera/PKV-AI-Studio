// The PKV command terminal. It understands a fixed command set and turns it into
// editing operations or API calls; there is no path from here to a system shell.
import { EFFECTS, RAMPS, TRANSITIONS } from '@/model/catalog'
import { applyOps } from '@/model/ops'
import { findClip, toRational } from '@/model/time'
import type { Operation } from '@/model/types'
import { errorText, useEditor } from '@/state/editor'
import { api, fileName } from './api'

type Kind = 'string' | 'int' | 'number' | 'bool' | 'ratio' | 'json'
/** Parameters per operation; a trailing ! marks required ones. Mirrors internal/edit. */
const OPERATIONS: Record<string, Record<string, Kind | `${Kind}!`>> = {
  'settings.update': { width: 'int', height: 'int', fps: 'ratio', sampleRate: 'int' },
  'media.remove': { assetId: 'string!' },
  'track.add': { id: 'string', kind: 'string!', name: 'string', index: 'int' },
  'track.update': { trackId: 'string!', name: 'string', muted: 'bool', hidden: 'bool', locked: 'bool', solo: 'bool' },
  'track.move': { trackId: 'string!', index: 'int!' },
  'track.delete': { trackId: 'string!' },
  'clip.add': { id: 'string', trackId: 'string!', assetId: 'string!', startUs: 'int', sourceStartUs: 'int', durationUs: 'int' },
  'clip.move': { clipId: 'string!', startUs: 'int', trackId: 'string' },
  'clip.trim': { clipId: 'string!', edge: 'string!', toUs: 'int!', ripple: 'bool' },
  'clip.split': { clipId: 'string!', atUs: 'int!', newId: 'string' },
  'clip.slip': { clipId: 'string!', sourceStartUs: 'int!' },
  'clip.speed': { clipId: 'string!', speed: 'ratio!', ripple: 'bool' },
  'clip.ramp': { clipId: 'string!', preset: 'string', points: 'json' },
  'clip.reverse': { clipId: 'string!', forward: 'bool' },
  'clip.freeze': { clipId: 'string!', atUs: 'int!', durationUs: 'int', newId: 'string' },
  'clip.delete': { clipId: 'string!', ripple: 'bool' },
  'clip.insert': { trackId: 'string!', clip: 'json!' },
  'clip.update': { clipId: 'string!', name: 'string', props: 'json', keys: 'json', mask: 'string', effects: 'json', transition: 'json', text: 'json' },
  'text.add': {
    id: 'string', trackId: 'string!', content: 'string!', startUs: 'int', durationUs: 'int', size: 'number', weight: 'int',
    color: 'string', align: 'string', background: 'bool', animation: 'string', x: 'number', y: 'number',
  },
  'effect.apply': { clipId: 'string!', effect: 'string!', amount: 'number' },
  'effect.remove': { clipId: 'string!', effect: 'string!' },
  'transition.add': { clipId: 'string!', type: 'string!', durationUs: 'int' },
  'transition.remove': { clipId: 'string!' },
  'keyframe.add': { clipId: 'string!', property: 'string!', atUs: 'int!', value: 'number!', ease: 'string' },
  'keyframe.remove': { clipId: 'string!', property: 'string!', atUs: 'int' },
}
const OTHER: Record<string, string> = {
  'project inspect': 'Show the open project',
  'project list': 'List projects in the core workspace',
  'project open <file>': 'Open a project from the core workspace',
  'timeline inspect': 'Show tracks and clips',
  'effect list': 'List effects',
  'transition list': 'List transitions',
  'ramp list': 'List speed ramps',
  'render': 'Export the open project; flags: ' + '--file --short-side --fps --codec --encoder --renderer --quality --video-bitrate --start-us --end-us',
  'render status': 'Show exports, or one export by id',
  'render cancel': 'Cancel an export by id',
  'hardware detect': 'Show verified hardware information',
  'script operations': 'List operations and their flags',
  undo: 'Undo the last edit',
  redo: 'Redo the last undone edit',
  clear: 'Clear this terminal',
}

const kebab = (s: string) => s.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`)

/** Splits a line into words, keeping quoted text together. */
export function words(line: string): string[] {
  const out: string[] = []
  for (const m of line.matchAll(/"((?:[^"\\]|\\.)*)"|'([^']*)'|(\S+)/g)) out.push(m[1] !== undefined ? m[1].replace(/\\(.)/g, '$1') : (m[2] ?? m[3]))
  return out
}

function ratio(text: string) {
  const m = /^(\d+)\/(\d+)$/.exec(text)
  if (m) return { num: Number(m[1]), den: Number(m[2]) }
  const n = Number(text)
  if (!(n > 0)) throw new Error(`"${text}" is not a ratio; use forms like 2, 0.5 or 30000/1001`)
  return toRational(n)
}

function parse(op: string, args: string[]): { operation: Operation; dryRun: boolean } {
  const spec = op === 'render' ? RENDER : OPERATIONS[op]
  const params: Record<string, unknown> = {}
  let dryRun = false
  for (let i = 0; i < args.length; i++) {
    const [flag, inline] = args[i].split(/=(.*)/s)
    if (flag === '--dry-run') {
      dryRun = true
      continue
    }
    if (flag === '--json') continue // output is always JSON here
    const name = Object.keys(spec).find((k) => `--${kebab(k)}` === flag)
    if (!name) throw new Error(`unknown flag ${args[i]} for ${op.replace('.', ' ')}`)
    const kind = spec[name].replace('!', '') as Kind
    if (kind === 'bool') {
      params[name] = inline !== 'false'
      continue
    }
    const value = inline ?? args[++i]
    if (value === undefined) throw new Error(`${flag} needs a value`)
    if (kind === 'int' && !/^-?\d+$/.test(value)) throw new Error(`${flag} must be a whole number`)
    if (kind === 'number' && !Number.isFinite(Number(value))) throw new Error(`${flag} must be a number`)
    params[name] = kind === 'int' || kind === 'number' ? Number(value) : kind === 'json' ? JSON.parse(value) : kind === 'ratio' ? ratio(value) : value
  }
  const missing = Object.keys(spec).filter((k) => spec[k].endsWith('!') && params[k] === undefined)
  if (missing.length) throw new Error(`missing ${missing.map((m) => `--${kebab(m)}`).join(', ')}`)
  return { operation: { op, params }, dryRun }
}

/** Flags of the render command, which is not an editing operation. */
const RENDER: Record<string, string> = {
  file: 'string', shortSide: 'int', fps: 'ratio', codec: 'string', encoder: 'string', renderer: 'string', quality: 'string', videoBitrate: 'int', startUs: 'int', endUs: 'int',
}

const usage = () =>
  [
    ...Object.entries(OTHER).map(([c, d]) => `${c.padEnd(22)} ${d}`),
    ...Object.entries(OPERATIONS).map(([op, p]) => `${op.replace('.', ' ').padEnd(22)} ${Object.entries(p).map(([k, v]) => (v.endsWith('!') ? `--${kebab(k)}` : `[--${kebab(k)}]`)).join(' ')}`),
  ].join('\n')

/** Checks operations without changing the project. */
export async function validate(operations: Operation[]) {
  const { source, project } = useEditor.getState()
  if (source.kind === 'core') return api.edit(source.file, operations, project.revision, true)
  applyOps(project, operations)
  return { revision: project.revision, dryRun: true, operations: operations.length }
}

export async function execute(operations: Operation[], label: string) {
  const editor = useEditor.getState()
  if (!(await editor.run(operations, label))) throw new Error(useEditor.getState().toast?.text ?? 'the edit failed')
  const { project } = useEditor.getState()
  const changed = operations.flatMap((o) => [o.params.clipId, o.params.newId, o.params.id]).filter((id): id is string => typeof id === 'string')
  return { revision: project.revision, clips: changed.map((id) => findClip(project, id)?.clip).filter(Boolean) }
}

/** Runs one command and returns text or a JSON-serializable result. */
export async function runCommand(line: string): Promise<{ output: unknown; error?: boolean }> {
  try {
    const args = words(line)
    if (args[0] === 'pkv-video') args.shift()
    const [group, verb, ...rest] = args
    const state = useEditor.getState()
    const name = [group, verb].filter(Boolean).join(' ')
    if (!group || group === 'help' || group === '--help') return { output: usage() }
    if (name === 'script operations') return { output: OPERATIONS }
    if (name.startsWith('project inspect')) return { output: state.project }
    if (name.startsWith('timeline inspect')) return { output: { revision: state.project.revision, tracks: state.project.tracks } }
    if (name === 'project list') return { output: await api.projects() }
    if (name === 'project open') {
      if (!rest[0]) throw new Error('give the project file name, for example: project open demo.json')
      await state.openCore(rest[0])
      return { output: { opened: rest[0] } }
    }
    if (name === 'effect list') return { output: EFFECTS }
    if (name === 'ramp list') return { output: RAMPS }
    if (name === 'transition list') return { output: TRANSITIONS }
    if (name === 'hardware detect') return { output: await api.hardware() }
    if (group === 'undo' || group === 'redo') {
      await state[group]()
      return { output: { revision: useEditor.getState().project.revision } }
    }
    if (name === 'render status') return { output: rest[0] ? (await api.renders()).find((j) => j.id === rest[0]) ?? 'unknown job' : await api.renders() }
    if (name === 'render cancel') {
      if (!rest[0]) throw new Error('give the job id shown by render status')
      return { output: await api.cancelRender(rest[0]) }
    }
    if (group === 'render') {
      const { operation, dryRun } = parse('render', args.slice(1))
      if (dryRun) throw new Error('render has no dry run')
      const { file, ...params } = operation.params as Record<string, any>
      const job = await state.startRender({ file: file ?? fileName(state.project.name, 'mp4'), ...params })
      return { output: job }
    }
    const op = `${group}.${verb}`
    if (!Object.hasOwn(OPERATIONS, op)) throw new Error(`unknown command "${name}". Type help for the list. This is not a system shell.`)
    const { operation, dryRun } = parse(op, rest)
    return { output: dryRun ? await validate([operation]) : await execute([operation], `Terminal: ${name}`) }
  } catch (e) {
    return { output: { error: errorText(e) }, error: true }
  }
}
