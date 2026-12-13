// Draws the library's thumbnails with the render engine, so each one shows the real
// effect. Needs a finished build. Usage: node scripts/make-thumbnails.mjs
import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { registerHooks } from 'node:module'

registerHooks({ load: (url, context, next) => next(url, url.endsWith('.json') ? { ...context, importAttributes: { type: 'json' } } : context) })
const root = path.resolve(import.meta.dirname, '..')
const { EFFECTS, FILTERS, TRANSITIONS, LOOKS } = await import('../frontend/src/model/catalog.ts')
const data = path.join(process.env.LOCALAPPDATA, 'PKV-AI-Studio')
const pkv = path.join(data, 'Build', 'pkv-video.exe')
const ffmpeg = path.join(data, 'Dependencies', 'ffmpeg', 'bin')
const env = { ...process.env, PKV_FFMPEG_DIR: ffmpeg }
const dir = mkdtempSync(path.join(tmpdir(), 'pkv-thumbs-'))
const out = path.join(root, 'frontend', 'public', 'looks')
mkdirSync(out, { recursive: true })
const demo = (name) => path.join(root, 'frontend', 'public', 'demo', name)

const clip = (trackId, id, assetId, startUs, sourceStartUs = 2_000_000) => ({ op: 'clip.add', params: { trackId, id, assetId, startUs, sourceStartUs, durationUs: 2_000_000 } })
const base = [
  { op: 'media.import', params: { id: 'a', path: demo('ocean-sunrise.mp4') } },
  { op: 'media.import', params: { id: 'b', path: demo('tea-hills.mp4') } },
  { op: 'track.add', params: { id: 'v', kind: 'video' } },
]
/** The moment at which a look changes most: the furthest keyframe value from normal, off the very edge. */
function moment(look) {
  const name = Object.keys(look.keys ?? {})[0]
  if (!name) return 1e6
  if (look.group === 'Opening') return 250_000
  if (look.group === 'Closing') return 1_600_000
  if (look.group === 'Camera movements' && !look.effects) return 1_950_000
  if (look.id === 'black-flash') return 60_000
  return /rack|passing|sweep/.test(look.id) ? 1_050_000 : look.id === 'flash-out' ? 1_850_000 : 100_000
}
const jobs = [
  ...LOOKS.map((l) => [`look-${l.id}`, [...base, clip('v', 'c', 'a', 0), { op: 'look.apply', params: { clipId: 'c', look: l.id } }], moment(l)]),
  ...EFFECTS.map((e) => [`effect-${e.id}`, [...base, clip('v', 'c', 'a', 0), { op: 'effect.apply', params: { clipId: 'c', effect: e.id } }], 1e6]),
  ...FILTERS.map((f) => [`filter-${f.id}`, [...base, clip('v', 'c', 'a', 0), { op: 'clip.update', params: { clipId: 'c', props: f.props } }], 1e6]),
  ...TRANSITIONS.map((t) => [`transition-${t.id}`, [...base, clip('v', 'c', 'a', 0), clip('v', 'd', 'b', 2e6), { op: 'transition.add', params: { clipId: 'd', type: t.id, durationUs: 1e6 } }], 2_450_000]),
]
const only = process.argv[2]
for (const [name, operations, at] of jobs) {
  if (only && !name.includes(only)) continue
  const project = path.join(dir, `${name}.json`)
  const script = path.join(dir, 'script.txt')
  const png = path.join(dir, `${name}.png`)
  writeFileSync(script, JSON.stringify({ operations }))
  const run = (exe, ...args) => execFileSync(exe, args, { env, stdio: ['ignore', 'ignore', 'inherit'] })
  run(pkv, 'project', 'create', project, '--width', '640', '--height', '360')
  run(pkv, 'script', 'execute', project, script)
  run(pkv, 'preview', 'frame', project, '--at-us', String(at), '-o', png)
  run(path.join(ffmpeg, 'ffmpeg.exe'), '-v', 'error', '-y', '-i', png, '-vf', 'scale=192:108:flags=area', '-q:v', '4', path.join(out, `${name}.jpg`))
}
rmSync(dir, { recursive: true, force: true })
console.log(`${jobs.length} thumbnails in ${out}`)
