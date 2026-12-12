// Thumbnails and waveforms, read once per asset from the actual media.
import type { Asset } from '@/model/types'

const THUMBS = 8
const THUMB_H = 48
export const PEAKS_PER_SECOND = 50

type Listener = () => void
const listeners = new Set<Listener>()
export const onMediaCache = (l: Listener) => {
  listeners.add(l)
  return () => void listeners.delete(l)
}

const strips = new Map<string, { frames: HTMLCanvasElement[]; seconds: number }>()
const peaks = new Map<string, Float32Array | null>()
// One job at a time: decoding is the most expensive thing this interface does.
let chain: Promise<void> = Promise.resolve()
const enqueue = (job: () => Promise<void>) => {
  chain = chain.then(job).catch(() => undefined).then(() => listeners.forEach((l) => l()))
}

export function thumbnails(asset: Asset | undefined) {
  if (!asset?.url || asset.kind === 'audio' || asset.kind === 'offline') return
  const known = strips.get(asset.url)
  if (known) return known
  const strip = { frames: [] as HTMLCanvasElement[], seconds: asset.durationUs / 1e6 || 1 }
  strips.set(asset.url, strip)
  enqueue(() => (asset.kind === 'image' ? still(asset.url!, strip.frames) : frames(asset.url!, strip)))
  return strip
}

const shrink = (src: CanvasImageSource, w: number, h: number) => {
  const c = document.createElement('canvas')
  c.height = THUMB_H
  c.width = Math.max(1, Math.round((THUMB_H * w) / h))
  c.getContext('2d')!.drawImage(src, 0, 0, c.width, c.height)
  return c
}

async function still(url: string, out: HTMLCanvasElement[]) {
  const img = new Image()
  img.src = url
  await img.decode()
  out.push(shrink(img, img.naturalWidth, img.naturalHeight))
}

async function frames(url: string, strip: { frames: HTMLCanvasElement[]; seconds: number }) {
  const v = document.createElement('video')
  v.muted = true
  v.preload = 'auto'
  const once = (event: string) =>
    new Promise<void>((resolve, reject) => {
      v.addEventListener(event, () => resolve(), { once: true })
      v.addEventListener('error', () => reject(new Error('media error')), { once: true })
      setTimeout(() => reject(new Error('timed out')), 8000)
    })
  const ready = once('loadeddata')
  v.src = url
  try {
    await ready
    for (let i = 0; i < THUMBS; i++) {
      const seeked = once('seeked')
      v.currentTime = ((i + 0.5) / THUMBS) * strip.seconds
      await seeked
      strip.frames.push(shrink(v, v.videoWidth, v.videoHeight))
    }
  } finally {
    v.removeAttribute('src')
    v.load()
  }
}

export function waveform(asset: Asset | undefined) {
  if (!asset?.url || asset.kind !== 'audio') return
  const known = peaks.get(asset.url)
  if (known !== undefined) return known
  peaks.set(asset.url, null)
  // Decoding expands audio to raw samples in memory, so very long files are skipped.
  if (asset.durationUs > 20 * 60e6) return null
  enqueue(async () => {
    const data = await (await fetch(asset.url!)).arrayBuffer()
    const rate = 8000
    const audio = await new OfflineAudioContext(1, 1, rate).decodeAudioData(data)
    const samples = audio.getChannelData(0)
    const step = rate / PEAKS_PER_SECOND
    const out = new Float32Array(Math.ceil(samples.length / step))
    let top = 0
    for (let i = 0; i < out.length; i++) {
      let peak = 0
      for (let j = i * step; j < Math.min(samples.length, (i + 1) * step); j++) peak = Math.max(peak, Math.abs(samples[j]))
      out[i] = peak
      top = Math.max(top, peak)
    }
    if (top > 0) for (let i = 0; i < out.length; i++) out[i] /= top
    peaks.set(asset.url!, out)
  })
  return null
}
