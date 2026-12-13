// Preview sound. Media elements run through Web Audio, with the same equaliser
// filters as the render engine. Compression is the browser's own, so it only
// comes close to the export.
import type { Project, Track } from '@/model/types'
import { transport } from '@/state/transport'

const gainOf = (db: number) => 10 ** (db / 20)

interface Strip {
  input: GainNode
  low: BiquadFilterNode
  mid: BiquadFilterNode
  high: BiquadFilterNode
  squeeze: DynamicsCompressorNode
  level: GainNode
  duck: GainNode
  meter: AnalyserNode
}

let ctx: AudioContext | undefined
let master: AnalyserNode
const strips = new Map<string, Strip>()
const sources = new WeakMap<HTMLMediaElement, { gain: GainNode; track?: string }>()
const samples = new Float32Array(1024)

const peakOf = (node?: AnalyserNode) => {
  if (!node || !transport.playing) return 0
  node.getFloatTimeDomainData(samples)
  return samples.reduce((m, v) => Math.max(m, Math.abs(v)), 0)
}
/** The current peak of a track, or of the whole mix, from 0 to 1 and above. */
export const peak = (track?: string) => (ctx ? peakOf(track === undefined ? master : strips.get(track)?.meter) : 0)

function start() {
  if (ctx) return ctx
  ctx = new AudioContext({ latencyHint: 'playback' })
  master = new AnalyserNode(ctx, { fftSize: 1024 })
  // The export limits its peaks too.
  const limit = new DynamicsCompressorNode(ctx, { threshold: -1, ratio: 20, knee: 0, attack: 0.002, release: 0.1 })
  limit.connect(master).connect(ctx.destination)
  mix = limit
  return ctx
}
let mix: AudioNode

function strip(id: string): Strip {
  const found = strips.get(id)
  if (found) return found
  const c = start()
  const s: Strip = {
    input: new GainNode(c),
    low: new BiquadFilterNode(c, { type: 'lowshelf', frequency: 120 }),
    mid: new BiquadFilterNode(c, { type: 'peaking', frequency: 1000, Q: 0.7 }),
    high: new BiquadFilterNode(c, { type: 'highshelf', frequency: 8000 }),
    squeeze: new DynamicsCompressorNode(c, { threshold: 0, ratio: 1, knee: 0, attack: 0.01, release: 0.15 }),
    level: new GainNode(c), duck: new GainNode(c), meter: new AnalyserNode(c, { fftSize: 1024 }),
  }
  s.input.connect(s.low).connect(s.mid).connect(s.high).connect(s.squeeze).connect(s.level).connect(s.duck).connect(s.meter).connect(mix)
  strips.set(id, s)
  return s
}

/** Plays an element at a gain through its track. Sound starts with the first playback. */
export function play(el: HTMLMediaElement, track: Track, gain: number) {
  if (!ctx && !transport.playing) return
  const c = start()
  if (c.state === 'suspended' && transport.playing) void c.resume()
  let s = sources.get(el)
  if (!s) {
    s = { gain: new GainNode(c, { gain: 0 }) }
    c.createMediaElementSource(el).connect(s.gain)
    sources.set(el, s)
  }
  if (s.track !== track.id) {
    s.gain.disconnect()
    s.gain.connect(strip(track.id).input)
    s.track = track.id
  }
  s.gain.gain.setTargetAtTime(gain, c.currentTime, 0.01)
}

export const drop = (el: HTMLMediaElement) => sources.get(el)?.gain.disconnect()

/** Follows the project's mixer settings; called for every drawn frame. */
export function update(p: Project) {
  if (!ctx) return
  for (const [id, s] of strips) {
    const a = p.tracks.find((t) => t.id === id)?.audio ?? {}
    s.low.gain.value = a.lowDb ?? 0
    s.mid.gain.value = a.midDb ?? 0
    s.high.gain.value = a.highDb ?? 0
    const squeeze = a.compress ?? 0
    const ratio = 1 + squeeze * 0.05
    s.squeeze.threshold.value = squeeze ? -10 - 0.2 * squeeze : 0
    s.squeeze.ratio.value = ratio
    // The browser adds more make-up gain than the engine does.
    const extra = squeeze ? (10 + 0.2 * squeeze) * (1 - 1 / ratio) * 0.2 : 0
    s.level.gain.value = gainOf((a.gainDb ?? 0) - extra)
    const heard = !!a.duckUnder && peakOf(strips.get(a.duckUnder)?.meter) > 0.01
    s.duck.gain.setTargetAtTime(heard ? gainOf(-(a.duckDb ?? 0)) : 1, ctx.currentTime, heard ? 0.05 : 0.4)
  }
}
