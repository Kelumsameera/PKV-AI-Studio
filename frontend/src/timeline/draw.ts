import { endOf, sourceTime, speedAt, speedOf } from '@/model/time'
import type { Clip, Project, Track, TrackKind } from '@/model/types'
import { PEAKS_PER_SECOND, thumbnails, waveform } from './mediaCache'

export const RULER_H = 26
export const ROW_H: Record<TrackKind, number> = { video: 58, audio: 42, text: 28, caption: 28, adjustment: 28 }
const GAP = 2

export interface View {
  width: number
  height: number
  scrollX: number
  scrollY: number
  /** Pixels per second. */
  zoom: number
}

/** A pending drag, drawn in place of the stored clip until it is dropped. */
export interface Ghost {
  clip: Clip
  trackId: string
  valid: boolean
}

export interface Row {
  track: Track
  top: number
  height: number
}

/** Visual tracks are listed top layer first, then audio. */
export function rowsOf(p: Project): Row[] {
  const visual = p.tracks.filter((t) => t.kind !== 'audio').reverse()
  let top = 0
  return [...visual, ...p.tracks.filter((t) => t.kind === 'audio')].map((track) => {
    const row = { track, top, height: ROW_H[track.kind] + GAP }
    top += row.height
    return row
  })
}

export const rowsHeight = (rows: Row[]) => (rows.length ? rows.at(-1)!.top + rows.at(-1)!.height : 0)

const COLORS = ['bg', 'panel', 'line', 'text', 'dim', 'faint', 'accent', 'teal', 'warn', 'danger', 'lane', 'lane-alt', 'clip-video', 'clip-audio', 'clip-text', 'clip-caption', 'clip-adjustment'] as const
type Palette = Record<(typeof COLORS)[number], string>

export function palette(): Palette {
  const css = getComputedStyle(document.documentElement)
  return Object.fromEntries(COLORS.map((c) => [c, css.getPropertyValue(`--${c}`).trim()])) as Palette
}

const FONT = '"Segoe UI Variable Text", "Segoe UI", "Nirmala UI", sans-serif'

interface Scene {
  project: Project
  rows: Row[]
  view: View
  colors: Palette
  selection: string[]
  ghosts: Ghost[]
  snapUs?: number
  showThumbs: boolean
  showWaves: boolean
}

/** Draws only what is visible, so cost follows the viewport and not the project. */
export function drawTimeline(ctx: CanvasRenderingContext2D, s: Scene) {
  const { view, colors, rows } = s
  const toX = (us: number) => (us / 1e6) * view.zoom - view.scrollX
  ctx.fillStyle = colors.bg
  ctx.fillRect(0, 0, view.width, view.height)

  ctx.save()
  ctx.beginPath()
  ctx.rect(0, RULER_H, view.width, view.height - RULER_H)
  ctx.clip()
  rows.forEach((row, i) => {
    const y = RULER_H + row.top - view.scrollY
    if (y > view.height || y + row.height < RULER_H) return
    const h = row.height - GAP
    ctx.fillStyle = i % 2 ? colors['lane-alt'] : colors.lane
    ctx.fillRect(0, y, view.width, h)
    const dimmed = row.track.hidden || (row.track.kind === 'audio' && row.track.muted)
    for (const clip of row.track.clips) {
      if (s.ghosts.some((g) => g.clip.id === clip.id)) continue
      const [x, end] = [toX(clip.startUs), toX(endOf(clip))]
      if (end < 0 || x > view.width) continue
      ctx.globalAlpha = dimmed ? 0.4 : 1
      drawClip(ctx, s, row.track, clip, x, y, end - x, h, s.selection.includes(clip.id))
    }
    ctx.globalAlpha = 1
    for (const g of s.ghosts) {
      if (g.trackId !== row.track.id) continue
      const x = toX(g.clip.startUs)
      ctx.globalAlpha = 0.85
      drawClip(ctx, s, row.track, g.clip, x, y, toX(endOf(g.clip)) - x, h, true)
      if (!g.valid) {
        ctx.globalAlpha = 0.45
        ctx.fillStyle = colors.danger
        ctx.fillRect(x, y, toX(endOf(g.clip)) - x, h)
      }
      ctx.globalAlpha = 1
    }
    if (row.track.locked) hatch(ctx, y, view.width, h, colors.dim)
  })
  for (const m of s.project.markers ?? []) {
    const x = Math.round(toX(m.timeUs))
    if (x < 0 || x > view.width) continue
    ctx.globalAlpha = 0.35
    ctx.fillStyle = colors.teal
    ctx.fillRect(x, RULER_H, 1, view.height)
    ctx.globalAlpha = 1
  }
  if (s.snapUs !== undefined) {
    ctx.fillStyle = colors.warn
    ctx.fillRect(Math.round(toX(s.snapUs)), RULER_H, 1, view.height)
  }
  ctx.restore()
  drawRuler(ctx, view, colors)
  ctx.fillStyle = colors.teal
  for (const m of s.project.markers ?? []) {
    const x = Math.round(toX(m.timeUs))
    if (x >= 0 && x <= view.width) ctx.fillRect(x - 1, RULER_H - 9, 3, 8)
  }
}

function hatch(ctx: CanvasRenderingContext2D, y: number, w: number, h: number, color: string) {
  ctx.save()
  ctx.beginPath()
  ctx.rect(0, y, w, h)
  ctx.clip()
  ctx.globalAlpha = 0.16
  ctx.strokeStyle = color
  ctx.beginPath()
  for (let x = -h; x < w; x += 9) {
    ctx.moveTo(x, y + h)
    ctx.lineTo(x + h, y)
  }
  ctx.stroke()
  ctx.restore()
}

const STEPS = [0.1, 0.2, 0.5, 1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 1800, 3600]

function drawRuler(ctx: CanvasRenderingContext2D, view: View, colors: Palette) {
  ctx.fillStyle = colors.panel
  ctx.fillRect(0, 0, view.width, RULER_H)
  ctx.fillStyle = colors.line
  ctx.fillRect(0, RULER_H - 1, view.width, 1)
  const major = STEPS.find((s) => s * view.zoom >= 72) ?? 7200
  const minor = major / 5
  ctx.font = `10px ${FONT}`
  ctx.textBaseline = 'alphabetic'
  ctx.textAlign = 'left'
  for (let i = Math.floor(view.scrollX / view.zoom / minor); ; i++) {
    const x = Math.round(i * minor * view.zoom - view.scrollX)
    if (x > view.width) break
    const isMajor = i % 5 === 0
    ctx.fillStyle = isMajor ? colors.faint : colors.line
    ctx.fillRect(x, isMajor ? 13 : 19, 1, isMajor ? 12 : 6)
    if (isMajor) {
      const t = i * minor
      const m = Math.floor(t / 60)
      const sec = t - m * 60
      ctx.fillStyle = colors.dim
      ctx.fillText(`${String(m).padStart(2, '0')}:${major < 1 ? sec.toFixed(1).padStart(4, '0') : String(Math.round(sec)).padStart(2, '0')}`, x + 4, 11)
    }
  }
}

function drawClip(ctx: CanvasRenderingContext2D, s: Scene, track: Track, clip: Clip, x: number, y: number, w: number, h: number, selected: boolean) {
  const { colors, view } = s
  const asset = s.project.assets.find((a) => a.id === clip.assetId)
  const offline = asset && !asset.url
  ctx.save()
  ctx.beginPath()
  ctx.roundRect(x + 0.5, y + 0.5, Math.max(2, w - 1), h - 1, 3)
  ctx.fillStyle = offline ? colors.danger : colors[`clip-${track.kind}`]
  ctx.fill()
  ctx.clip()

  const left = Math.max(x, 0)
  const right = Math.min(x + w, view.width)
  const labelled = w > 24
  const header = h > 34 && labelled ? 15 : 0

  if (track.kind === 'video' && s.showThumbs) {
    const strip = thumbnails(asset)
    if (strip?.frames.length) {
      const th = h - header - 2
      const tw = (strip.frames[0].width / strip.frames[0].height) * th
      for (let tx = x + Math.floor((left - x) / tw) * tw; tx < right; tx += tw) {
        const local = sourceTime(clip, Math.min(clip.durationUs, ((tx - x + tw / 2) / view.zoom) * 1e6)) / 1e6
        const i = Math.floor((local / strip.seconds) * strip.frames.length)
        ctx.drawImage(strip.frames[Math.min(strip.frames.length - 1, Math.max(0, i))], tx, y + header + 1, tw, th)
      }
    }
  }
  if (track.kind === 'audio' && s.showWaves) {
    const peaks = waveform(asset)
    if (peaks) {
      const base = y + h - 2
      const room = h - header - 5
      const gain = Math.min(1.5, (clip.props?.volume ?? 100) / 100)
      ctx.fillStyle = colors.teal
      ctx.beginPath()
      const at = (px: number) => Math.floor((sourceTime(clip, ((px - x) / view.zoom) * 1e6) / 1e6) * PEAKS_PER_SECOND)
      for (let px = Math.floor(left); px < right; px += 2) {
        // The loudest peak under each bar, so transients survive zooming out.
        let peak = 0
        const [from, to] = [at(px), at(px + 2)].sort((a, b) => a - b)
        for (let i = Math.max(0, from); i <= Math.min(peaks.length - 1, to); i++) peak = Math.max(peak, peaks[i])
        const bar = Math.max(1, peak * gain * room)
        ctx.rect(px, base - Math.min(bar, room), 1, Math.min(bar, room))
      }
      ctx.fill()
    }
  }

  if (clip.transition && w > 8) {
    const tw = Math.min(w, (clip.transition.durationUs / 1e6) * view.zoom)
    ctx.fillStyle = 'rgba(255,255,255,0.28)'
    ctx.beginPath()
    ctx.moveTo(x, y)
    ctx.lineTo(x + tw, y)
    ctx.lineTo(x, y + h)
    ctx.fill()
    ctx.fillStyle = '#fff'
    ctx.fillRect(x, y, 2, h)
  }

  if (labelled) {
    const textX = Math.max(x, 0) + 6
    const badge = [offline && 'Offline', clip.group && 'Group', clip.freeze && 'Still', clip.reverse && 'Reversed', clip.ramp && 'Ramp', clip.speed && `${Math.round(speedOf(clip) * 100) / 100}x`, clip.effects?.length && `fx ${clip.effects.length}`].filter(Boolean).join('  ')
    ctx.font = `11px ${FONT}`
    ctx.textBaseline = 'middle'
    ctx.textAlign = 'left'
    const label = [clip.text?.content.replaceAll('\n', ' ') || clip.name || clip.id, badge].filter(Boolean).join('   ')
    const textY = header ? y + 8 : y + h / 2
    if (header) {
      ctx.fillStyle = 'rgba(0,0,0,0.28)'
      ctx.fillRect(x, y, w, header)
    }
    ctx.fillStyle = '#fff'
    ctx.fillText(label, textX, textY + 0.5)
  }

  if (clip.ramp && w > 24) {
    // The line rises where the clip plays faster.
    const room = h - header - 8
    const average = speedOf(clip)
    ctx.strokeStyle = '#ffd479'
    ctx.lineWidth = 1.5
    ctx.beginPath()
    for (let px = left; px <= right; px += 3) {
      const speed = speedAt(clip, Math.min(clip.durationUs, ((px - x) / view.zoom) * 1e6)) / average
      ctx.lineTo(px, y + h - 4 - room * Math.min(1, Math.max(0, 0.5 + Math.log2(speed) / 5)))
    }
    ctx.stroke()
  }

  const times = new Set(Object.values(clip.keys ?? {}).flatMap((k) => k.map((f) => f.atUs)))
  if (times.size) {
    ctx.fillStyle = '#ffd479'
    ctx.beginPath()
    for (const at of times) {
      if (at < 0 || at > clip.durationUs) continue
      const kx = Math.min(x + w - 5, Math.max(x + 5, x + (at / 1e6) * view.zoom))
      const ky = y + h - 6
      ctx.moveTo(kx, ky - 3.5)
      ctx.lineTo(kx + 3.5, ky)
      ctx.lineTo(kx, ky + 3.5)
      ctx.lineTo(kx - 3.5, ky)
    }
    ctx.fill()
  }
  ctx.restore()

  if (selected) {
    ctx.strokeStyle = colors.accent
    ctx.lineWidth = 2
    ctx.beginPath()
    ctx.roundRect(x + 1, y + 1, Math.max(2, w - 2), h - 2, 3)
    ctx.stroke()
    if (w > 18) {
      ctx.fillStyle = colors.accent
      ctx.fillRect(x + 1, y + 1, 4, h - 2)
      ctx.fillRect(x + w - 5, y + 1, 4, h - 2)
    }
  }
}
