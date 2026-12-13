// Browser preview compositor (development adapter). It plays media with HTML video
// and audio elements and draws to a 2D canvas while playing. Paused frames and exports
// come from the native engine, which this only approximates.
import { effectAmount } from '@/model/catalog'
import { endOf, projectEnd, propAt, sourceTime, speedAt } from '@/model/time'
import * as audio from './audio'
import type { Asset, Clip, NumericProp, Project, Props, TextStyle, Track } from '@/model/types'
import { defaults } from '@/model/types'
import { transport } from '@/state/transport'

const FONT = '"Segoe UI Variable Display", "Segoe UI", "Nirmala UI", "Iskoola Pota", sans-serif'
const PRELOAD_US = 1.5e6
const clamp = (v: number, lo = 0, hi = 1) => Math.min(hi, Math.max(lo, v))
const ease = (t: number) => t * t * (3 - 2 * t)

interface Player {
  el: HTMLVideoElement | HTMLAudioElement
  url: string
}

/** A clip to draw now, with its time relative to the clip start. */
interface Layer {
  clip: Clip
  asset?: Asset
  localUs: number
}

export class Compositor {
  private ctx: CanvasRenderingContext2D
  private scratch = document.createElement('canvas')
  private grain?: HTMLCanvasElement
  private channel?: HTMLCanvasElement
  private sharp?: { node: SVGFilterElement; key: string }
  private players = new Map<string, Player>()
  private images = new Map<string, HTMLImageElement>()
  private filters = new Map<string, { node: SVGFilterElement; key: string }>()
  private svg: SVGSVGElement
  private project?: Project
  private backdrop = '#000'
  private frameMs = 1000 / 30
  private lastDraw = 0
  private pending = 0
  private unsubscribe: () => void

  constructor(private canvas: HTMLCanvasElement) {
    this.ctx = canvas.getContext('2d', { alpha: false })!
    this.svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
    this.svg.setAttribute('style', 'position:absolute;width:0;height:0')
    document.body.append(this.svg)
    this.unsubscribe = transport.subscribe(this.onTransport)
  }

  destroy() {
    this.unsubscribe()
    cancelAnimationFrame(this.pending)
    for (const id of [...this.players.keys()]) this.release(id)
    this.svg.remove()
  }

  configure(project: Project, height: number, fps: number, backdrop: string) {
    this.project = project
    this.backdrop = backdrop
    this.frameMs = 1000 / fps
    // The preview size refers to the short side, as 1080p does for vertical video.
    const { width: w, height: h } = project.settings
    const scale = Math.min(1, height / Math.min(w, h))
    const [cw, ch] = [Math.round(w * scale), Math.round(h * scale)]
    for (const c of [this.canvas, this.scratch]) if (c.width !== cw || c.height !== ch) [c.width, c.height] = [cw, ch]
    this.invalidate()
  }

  /** Redraws once on the next animation frame. */
  invalidate = () => {
    if (this.pending) return
    this.pending = requestAnimationFrame(() => {
      this.pending = 0
      this.draw()
    })
  }

  private onTransport = () => {
    if (!transport.playing) return this.invalidate()
    const now = performance.now()
    if (now - this.lastDraw >= this.frameMs - 4) this.draw()
  }

  private draw() {
    const p = this.project
    if (!p) return
    this.lastDraw = performance.now()
    const { ctx, canvas } = this
    const end = projectEnd(p)
    // At the very end, hold the last frame instead of going black.
    const now = end > 0 && transport.timeUs >= end ? end - 1 : transport.timeUs
    ctx.setTransform(1, 0, 0, 1, 0, 0)
    ctx.globalAlpha = 1
    ctx.filter = 'none'
    ctx.fillStyle = this.backdrop
    ctx.fillRect(0, 0, canvas.width, canvas.height)

    const solo = p.tracks.some((t) => t.solo)
    const needed = new Set<string>()
    for (const track of p.tracks) {
      const audible = !track.muted && (!solo || !!track.solo)
      this.syncMedia(p, track, now, audible, needed)
      if (track.kind === 'audio' || track.hidden) continue
      const i = track.clips.findIndex((c) => c.startUs <= now && now < endOf(c))
      if (i < 0) continue
      const clip = track.clips[i]
      const layer = this.layer(p, clip, now)
      const before = track.clips[i - 1]
      const t = clip.transition ? (now - clip.startUs) / Math.min(clip.transition.durationUs, clip.durationUs) : 1
      if (clip.transition && t < 1) {
        const outgoing = before && endOf(before) === clip.startUs ? this.layer(p, before, now) : undefined
        this.transition(clip.transition.type, clamp(t), layer, outgoing)
      } else this.drawLayer(layer)
    }
    for (const id of [...this.players.keys()]) if (!needed.has(id)) this.release(id)
    audio.update(p)
    for (const id of [...this.filters.keys()]) {
      if (!p.tracks.some((t) => t.clips.some((c) => c.id === id))) {
        this.filters.get(id)!.node.remove()
        this.filters.delete(id)
      }
    }
  }

  private layer(p: Project, clip: Clip, now: number): Layer {
    return { clip, asset: p.assets.find((a) => a.id === clip.assetId), localUs: now - clip.startUs }
  }

  // --- Media elements -------------------------------------------------------

  private syncMedia(p: Project, track: Track, now: number, audible: boolean, needed: Set<string>) {
    track.clips.forEach((clip, i) => {
      const asset = p.assets.find((a) => a.id === clip.assetId)
      if (!asset?.url || (asset.kind !== 'video' && asset.kind !== 'audio')) return
      // The outgoing side of a transition keeps playing past the cut.
      const tail = track.clips[i + 1]?.transition?.durationUs ?? 0
      const playEnd = endOf(clip) + tail
      if (now < clip.startUs - PRELOAD_US || now >= playEnd) return
      needed.add(clip.id)
      const el = this.player(clip.id, asset)
      const inside = now >= clip.startUs
      const localUs = Math.max(0, now - clip.startUs)
      const target = Math.min(sourceTime(clip, localUs) / 1e6, asset.durationUs / 1e6 - 0.02)
      el.playbackRate = clamp(speedAt(clip, localUs), 0.0625, 16)

      const fadeIn = clip.props?.fadeInUs ? clamp(localUs / clip.props.fadeInUs) : 1
      const fadeOut = clip.props?.fadeOutUs ? clamp((clip.durationUs - localUs) / clip.props.fadeOutUs) : 1
      const gain = inside && localUs < clip.durationUs ? (propAt(clip, 'volume', localUs) / 100) * fadeIn * fadeOut : 0
      const sounding = audible && asset.hasAudio && !clip.reverse && !clip.freeze
      el.muted = !sounding
      if (sounding) audio.play(el, track, gain)

      // Browsers cannot play backwards, so a reversed clip steps through still frames without sound.
      const running = transport.playing && inside && !clip.reverse && !clip.freeze && target < asset.durationUs / 1e6 - 0.05
      const drift = Math.abs(el.currentTime - target)
      if (running) {
        if (drift > 0.25 && !el.seeking) el.currentTime = target
        if (el.paused) void el.play().catch(() => undefined) // blocked autoplay leaves a still frame
      } else {
        if (!el.paused) el.pause()
        if (drift > 0.015 && !el.seeking && el.readyState > 0) el.currentTime = target
      }
    })
  }

  private player(id: string, asset: Asset) {
    const existing = this.players.get(id)
    if (existing && existing.url === asset.url) return existing.el
    if (existing) this.release(id)
    const el = document.createElement(asset.kind === 'video' ? 'video' : 'audio')
    if (el instanceof HTMLVideoElement) el.playsInline = true
    el.preload = 'auto'
    el.src = asset.url!
    for (const event of ['seeked', 'loadeddata'] as const) el.addEventListener(event, this.invalidate)
    this.players.set(id, { el, url: asset.url! })
    return el
  }

  private release(id: string) {
    const el = this.players.get(id)?.el
    if (!el) return
    for (const event of ['seeked', 'loadeddata'] as const) el.removeEventListener(event, this.invalidate)
    el.pause()
    audio.drop(el)
    el.removeAttribute('src')
    el.load() // frees the decoder
    this.players.delete(id)
  }

  private source(layer: Layer): CanvasImageSource | undefined {
    const { asset, clip } = layer
    if (!asset?.url) return
    if (asset.kind === 'image') {
      let img = this.images.get(asset.url)
      if (!img) {
        img = new Image()
        img.onload = this.invalidate
        img.src = asset.url
        this.images.set(asset.url, img)
      }
      return img.complete && img.naturalWidth ? img : undefined
    }
    const el = this.players.get(clip.id)?.el
    return el instanceof HTMLVideoElement && el.readyState >= 2 ? el : undefined
  }

  // --- Drawing --------------------------------------------------------------

  private drawLayer(layer: Layer, alpha = 1, dx = 0, dy = 0, zoom = 1, blur = 0, turn = 0) {
    const { ctx, canvas } = this
    const { clip, localUs } = layer
    const value = (k: NumericProp) => propAt(clip, k, localUs)
    const effects = clip.effects ?? []
    // 1 is an effect's normal look, 0 means off.
    const fx = (e: string) => (effects.includes(e) ? value(effectAmount(e)!) / 100 : 0)
    const [w, h] = [canvas.width, canvas.height]

    if (!clip.assetId && !clip.text) {
      this.grade(clip, value, fx)
      this.overlays(effects, fx, localUs)
      return
    }
    const opacity = (value('opacity') / 100) * alpha
    if (opacity <= 0) return
    let [x, y] = [(value('x') / 100) * w + dx * w, (value('y') / 100) * h + dy * h]
    const t = localUs / 1e6
    const [shake, handheld] = [fx('shake'), fx('handheld')]
    x += (Math.sin(t * 31) + Math.sin(t * 47 + 1)) * w * 0.004 * shake
    y += (Math.sin(t * 37 + 2) + Math.sin(t * 53)) * h * 0.005 * shake
    x += (Math.sin(t * 1.7) + 0.6 * Math.sin(t * 2.9 + 1)) * w * 0.006 * handheld
    y += (Math.sin(t * 1.3 + 2) + 0.6 * Math.sin(t * 2.3)) * h * 0.008 * handheld
    turn += Math.sin(t * 1.1 + 0.5) * 0.5 * handheld
    zoom *= 1 + 0.05 * handheld
    ctx.save()
    ctx.globalAlpha = opacity
    const [ax, ay] = [(value('anchorX') / 100 - 0.5) * w, (value('anchorY') / 100 - 0.5) * h]
    const scale = (value('scale') / 100) * zoom
    ctx.translate(w / 2 + x + ax, h / 2 + y + ay)
    ctx.rotate(((value('rotation') + turn) * Math.PI) / 180)
    ctx.scale(effects.includes('mirror') ? -scale : scale, scale)
    ctx.translate(-ax, -ay)

    if (clip.text) {
      ctx.filter = blur ? `blur(${blur * h}px)` : 'none'
      this.drawText(clip.text, localUs, clip.durationUs, opacity)
    } else {
      ctx.filter = this.filterFor(clip, value, fx, blur) || 'none'
      this.drawMedia(layer, value, fx)
    }
    ctx.restore()
    if (effects.length && clip.assetId) this.overlays(effects, fx, localUs)
  }

  private drawMedia(layer: Layer, value: (k: NumericProp) => number, fx: (e: string) => number) {
    const { ctx, canvas } = this
    const src = this.source(layer)
    const { asset, clip } = layer
    const [sw, sh] = [asset?.width ?? 16, asset?.height ?? 9]
    const fit = Math.min(canvas.width / sw, canvas.height / sh)
    const [w, h] = [sw * fit, sh * fit]
    if (!src) {
      if (asset && !asset.url) {
        ctx.filter = 'none'
        ctx.fillStyle = '#3a1d22'
        ctx.fillRect(-w / 2, -h / 2, w, h)
        ctx.fillStyle = '#ff9c9c'
        ctx.textAlign = 'center'
        ctx.font = `${h * 0.06}px ${FONT}`
        ctx.fillText('Media offline', 0, 0)
      }
      return
    }
    const [l, t, r, b] = [value('cropL'), value('cropT'), value('cropR'), value('cropB')].map((v) => clamp(v / 100))
    if (l + r >= 1 || t + b >= 1) return
    const mask = clip.props?.mask ?? 'none'
    const blocks = fx('pixelate')
    const paint = (c: CanvasRenderingContext2D, image: CanvasImageSource) => {
      if (blocks > 0.02) c.imageSmoothingEnabled = false
      c.drawImage(image, l * sw, t * sh, (1 - l - r) * sw, (1 - t - b) * sh,
        -w / 2 + l * w, -h / 2 + t * h, (1 - l - r) * w, (1 - t - b) * h)
      c.imageSmoothingEnabled = true
    }
    let image = src
    if (blocks > 0.02) image = this.pixelated(src, sw, sh, Math.min(sh, Math.max(2, Math.round(36 / blocks))))
    if (mask === 'none') paint(ctx, image)
    else {
      // Masked media is cut out on a scratch canvas, then drawn with the clip's transform.
      const s = this.scratch.getContext('2d')!
      const [cw, ch] = [canvas.width, canvas.height]
      s.setTransform(1, 0, 0, 1, 0, 0)
      s.globalCompositeOperation = 'source-over'
      s.filter = 'none'
      s.clearRect(0, 0, cw, ch)
      s.translate(cw / 2, ch / 2)
      paint(s, image)
      s.globalCompositeOperation = 'destination-in'
      const size = clamp(value('maskSize') / 100)
      const feather = (value('maskFeather') / 100) * h * 0.25
      s.filter = feather > 0.5 ? `blur(${feather}px)` : 'none'
      s.beginPath()
      if (mask === 'ellipse') s.ellipse(0, 0, (w / 2) * size, (h / 2) * size, 0, 0, Math.PI * 2)
      else if (mask === 'rectangle') s.roundRect((-w / 2) * size, (-h / 2) * size, w * size, h * size, h * 0.03)
      else s.rect(-cw, -ch, cw * 2, ch + (size - 0.5) * h)
      s.fill()
      ctx.drawImage(this.scratch, -cw / 2, -ch / 2)
    }
    const glow = clamp(fx('glow') * 0.55)
    if (glow > 0) {
      ctx.globalCompositeOperation = 'screen'
      ctx.globalAlpha *= glow
      ctx.filter = `blur(${h * 0.035}px) brightness(0.9) contrast(1.5)`
      paint(ctx, image)
    }
  }

  private pixelated(src: CanvasImageSource, sw: number, sh: number, rows: number) {
    const s = this.scratch.getContext('2d')!
    const [tw, th] = [Math.max(1, Math.round((rows * sw) / sh)), rows]
    s.setTransform(1, 0, 0, 1, 0, 0)
    s.filter = 'none'
    s.globalCompositeOperation = 'copy'
    s.drawImage(src, 0, 0, tw, th)
    s.globalCompositeOperation = 'source-over'
    const small = document.createElement('canvas')
    small.width = sw
    small.height = sh
    const c = small.getContext('2d')!
    c.imageSmoothingEnabled = false
    c.drawImage(this.scratch, 0, 0, tw, th, 0, 0, sw, sh)
    return small
  }

  /** Applies an adjustment layer to everything drawn so far. */
  private grade(clip: Clip, value: (k: NumericProp) => number, fx: (e: string) => number) {
    const filter = this.filterFor(clip, value, fx, 0)
    const { ctx, canvas, scratch } = this
    if (!filter) return
    const s = scratch.getContext('2d')!
    s.setTransform(1, 0, 0, 1, 0, 0)
    s.filter = 'none'
    s.globalCompositeOperation = 'copy'
    s.drawImage(canvas, 0, 0)
    s.globalCompositeOperation = 'source-over'
    ctx.save()
    ctx.globalAlpha = value('opacity') / 100
    ctx.filter = filter
    ctx.drawImage(scratch, 0, 0)
    ctx.restore()
  }

  private filterFor(clip: Clip, value: (k: NumericProp) => number, fx: (e: string) => number, blur: number) {
    const parts: string[] = []
    const tone = this.toneCurve(clip.id, value)
    if (tone) parts.push(tone)
    const saturation = value('saturation')
    if (saturation) parts.push(`saturate(${1 + saturation / 100})`)
    if (value('hue')) parts.push(`hue-rotate(${value('hue')}deg)`)
    const [mono, sepia] = [clamp(fx('mono')), clamp(fx('sepia') * 0.85)]
    if (mono) parts.push(`grayscale(${mono})`)
    if (sepia) parts.push(`sepia(${sepia})`)
    const radius = blur + fx('blur') * 0.012
    if (radius) parts.push(`blur(${radius * this.canvas.height}px)`)
    return parts.join(' ')
  }

  /** Builds one lookup table per channel for every tonal adjustment. */
  private toneCurve(id: string, value: (k: NumericProp) => number) {
    const tones = (['exposure', 'brightness', 'contrast', 'temperature', 'highlights', 'shadows', 'tint', 'whites', 'blacks'] as const).map((k) => value(k) / 100)
    const [ex, br, co, te, hi, sh, ti, wh, bl] = tones
    if (tones.every((v) => !v)) return ''
    const key = tones.map((v) => v.toFixed(3)).join()
    let f = this.filters.get(id)
    if (f?.key !== key) {
      const table = (gain: number) =>
        Array.from({ length: 33 }, (_, i) => {
          let v = (i / 32) * 2 ** (ex * 2) * gain + br * 0.4
          v = (v - 0.5) * (co < 0 ? 1 + co * 0.8 : 1 + co * 1.5) + 0.5
          const c = clamp(v)
          v += sh * 0.35 * c * (1 - c) ** 2 * 4 + hi * 0.35 * c ** 2 * (1 - c) * 4 + wh * 0.3 * c ** 3 + bl * 0.3 * (1 - c) ** 3
          return clamp(v).toFixed(4)
        }).join(' ')
      const node = f?.node ?? document.createElementNS('http://www.w3.org/2000/svg', 'filter')
      node.id = `tone-${id.replace(/[^\w-]/g, '_')}`
      node.setAttribute('color-interpolation-filters', 'sRGB')
      node.innerHTML = `<feComponentTransfer><feFuncR type="table" tableValues="${table(1 + te * 0.22 + ti * 0.08)}"/><feFuncG type="table" tableValues="${table(1 + te * 0.03 - ti * 0.16)}"/><feFuncB type="table" tableValues="${table(1 - te * 0.28 + ti * 0.08)}"/></feComponentTransfer>`
      if (!f) this.svg.append(node)
      f = { node, key }
      this.filters.set(id, f)
    }
    return `url(#${f.node.id})`
  }

  private overlays(effects: string[], fx: (e: string) => number, localUs: number) {
    const { ctx, canvas } = this
    const [w, h] = [canvas.width, canvas.height]
    const t = localUs / 1e6
    ctx.save()
    for (const e of effects) {
      const k = e === 'mirror' ? 0 : fx(e)
      if (k <= 0) continue
      ctx.globalCompositeOperation = 'source-over'
      ctx.globalAlpha = 1
      if (e === 'vignette') {
        const g = ctx.createRadialGradient(w / 2, h / 2, Math.min(w, h) * 0.35, w / 2, h / 2, Math.hypot(w, h) / 2)
        g.addColorStop(0, 'rgba(0,0,0,0)')
        g.addColorStop(1, `rgba(0,0,0,${clamp(0.6 * k)})`)
        ctx.fillStyle = g
        ctx.fillRect(0, 0, w, h)
      } else if (e === 'letterbox') {
        const bar = Math.min(h / 2, ((h - w / 2.39) / 2) * k)
        ctx.fillStyle = '#000'
        if (bar > 0) {
          ctx.fillRect(0, 0, w, bar)
          ctx.fillRect(0, h - bar, w, bar)
        }
      } else if (e === 'grain') {
        ctx.globalCompositeOperation = 'overlay'
        ctx.globalAlpha = clamp(0.28 * k)
        const frame = Math.floor(t * 24)
        const tile = (this.grain ??= noiseTile())
        for (let x = -((frame * 97) % 256); x < w; x += 256) for (let y = -((frame * 61) % 256); y < h; y += 256) ctx.drawImage(tile, x, y)
      } else if (e === 'leak') {
        ctx.globalCompositeOperation = 'screen'
        this.leak(clamp((0.5 + 0.35 * Math.sin(t * 1.3)) * k), w * (0.5 + 0.5 * Math.sin(t * 0.6)))
      } else if (e === 'flicker') {
        ctx.globalAlpha = clamp((0.1 + 0.1 * Math.sin(t * 43) * Math.sin(t * 29)) * k)
        ctx.fillStyle = '#000'
        ctx.fillRect(0, 0, w, h)
      } else if (e === 'rgb') this.split(Math.round(0.004 * w * k))
      else if (e === 'sharpen') this.sharpen(0.15 * k)
      else if (e === 'flare') this.flare(clamp(k), t)
    }
    ctx.restore()
  }

  /** Copies the canvas to the scratch canvas. */
  private copy() {
    const s = this.scratch.getContext('2d')!
    s.setTransform(1, 0, 0, 1, 0, 0)
    s.filter = 'none'
    s.globalCompositeOperation = 'copy'
    s.drawImage(this.canvas, 0, 0)
    s.globalCompositeOperation = 'source-over'
  }

  /** Red moves left and blue moves right, as in the engine. */
  private split(shift: number) {
    if (shift <= 0) return
    const { ctx, canvas } = this
    const channel = (this.channel ??= document.createElement('canvas'))
    if (channel.width !== canvas.width || channel.height !== canvas.height) [channel.width, channel.height] = [canvas.width, canvas.height]
    this.copy()
    const c = channel.getContext('2d')!
    ctx.fillStyle = '#000'
    ctx.fillRect(0, 0, canvas.width, canvas.height)
    ctx.globalCompositeOperation = 'lighter'
    for (const [color, x] of [['#f00', -shift], ['#0f0', 0], ['#00f', shift]] as const) {
      c.globalCompositeOperation = 'copy'
      c.drawImage(this.scratch, 0, 0)
      c.globalCompositeOperation = 'multiply'
      c.fillStyle = color
      c.fillRect(0, 0, canvas.width, canvas.height)
      ctx.drawImage(channel, x, 0)
    }
  }

  private sharpen(weight: number) {
    const key = weight.toFixed(3)
    if (this.sharp?.key !== key) {
      const node = this.sharp?.node ?? document.createElementNS('http://www.w3.org/2000/svg', 'filter')
      node.id = 'preview-sharpen'
      node.setAttribute('color-interpolation-filters', 'sRGB')
      node.innerHTML = `<feConvolveMatrix order="3" divisor="1" edgeMode="duplicate" preserveAlpha="true" kernelMatrix="0 ${-weight} 0 ${-weight} ${1 + 4 * weight} ${-weight} 0 ${-weight} 0"/>`
      if (!this.sharp) this.svg.append(node)
      this.sharp = { node, key }
    }
    this.copy()
    this.ctx.filter = 'url(#preview-sharpen)'
    this.ctx.drawImage(this.scratch, 0, 0)
    this.ctx.filter = 'none'
  }

  private flare(k: number, t: number) {
    const { ctx, canvas } = this
    const [w, h] = [canvas.width, canvas.height]
    const [x, y] = [w * (0.28 + 0.08 * Math.sin(t * 0.5)), h * 0.24]
    const [cx, cy] = [w / 2 - x, h / 2 - y]
    ctx.globalCompositeOperation = 'screen'
    for (const [along, radius, ...rgb] of [[0, 0.42, 0.9, 0.72, 0.45], [0, 0.07, 1, 1, 0.95], [0.7, 0.05, 0.1, 0.28, 0.4], [1.5, 0.09, 0.3, 0.16, 0.36], [1.9, 0.14, 0.1, 0.26, 0.2]]) {
      const [px, py] = [x + cx * along, y + cy * along]
      const g = ctx.createRadialGradient(px, py, 0, px, py, radius * w)
      for (let i = 0; i <= 8; i++) g.addColorStop(i / 8, `rgb(${rgb.map((v) => Math.round(255 * v * k * (1 - (i / 8) ** 2) ** 3)).join()})`)
      ctx.fillStyle = g
      ctx.fillRect(px - radius * w, py - radius * w, radius * w * 2, radius * w * 2)
    }
  }

  private leak(strength: number, x: number) {
    const { ctx, canvas } = this
    const r = canvas.width * 0.6
    const g = ctx.createRadialGradient(x, 0, 0, x, 0, r)
    g.addColorStop(0, `rgba(255,170,70,${strength})`)
    g.addColorStop(0.5, `rgba(255,80,40,${strength * 0.45})`)
    g.addColorStop(1, 'rgba(255,60,30,0)')
    ctx.fillStyle = g
    ctx.fillRect(0, 0, canvas.width, canvas.height)
  }

  private transition(type: string, t: number, next: Layer, prev?: Layer) {
    const { ctx, canvas } = this
    const [w, h] = [canvas.width, canvas.height]
    const e = ease(t)
    const old = (alpha = 1, dx = 0, zoom = 1, blur = 0, turn = 0) => prev && this.drawLayer(prev, alpha, dx, 0, zoom, blur, turn)
    const cover = (color: string, alpha: number) => {
      ctx.save()
      ctx.globalAlpha = clamp(alpha)
      ctx.fillStyle = color
      ctx.fillRect(0, 0, w, h)
      ctx.restore()
    }
    const clipped = (path: () => void) => {
      old()
      ctx.save()
      ctx.beginPath()
      path()
      ctx.clip()
      this.drawLayer(next)
      ctx.restore()
    }
    switch (type) {
      case 'fade-black':
      case 'fade-white':
        if (t < 0.5) old()
        else this.drawLayer(next)
        return cover(type === 'fade-black' ? '#000' : '#fff', 1 - Math.abs(t - 0.5) * 2)
      case 'flash':
        if (t < 0.35) old()
        else this.drawLayer(next)
        return cover('#fff', t < 0.35 ? t / 0.35 : ((1 - t) / 0.65) ** 1.6)
      case 'burn':
        old()
        this.drawLayer(next, e)
        ctx.save()
        ctx.globalCompositeOperation = 'screen'
        this.leak(Math.sin(Math.PI * t), w * t)
        this.leak(Math.sin(Math.PI * t) * 0.8, w * (1 - t * 0.6))
        ctx.restore()
        return
      case 'wipe':
        return clipped(() => ctx.rect(0, 0, w * e, h))
      case 'iris':
        return clipped(() => ctx.arc(w / 2, h / 2, (Math.hypot(w, h) / 2) * e, 0, Math.PI * 2))
      case 'shutter':
        return clipped(() => {
          for (let i = 0; i < 8; i++) ctx.rect(0, (h / 8) * i, w, (h / 8) * e)
        })
      case 'slide':
        old()
        return this.drawLayer(next, 1, 1 - e)
      case 'push':
        old(1, -e)
        return this.drawLayer(next, 1, 1 - e)
      case 'whip': {
        const blur = Math.sin(Math.PI * t) * 0.03
        old(1, -e, 1, blur)
        return this.drawLayer(next, 1, 1 - e, 0, 1, blur)
      }
      case 'zoom':
        old(1, 0, 1 + e * 0.6)
        return this.drawLayer(next, e, 0, 0, 0.8 + e * 0.2)
      case 'zoom-out':
        old()
        return this.drawLayer(next, e, 0, 0, 1.6 - e * 0.6)
      case 'spin': {
        const blur = Math.sin(Math.PI * t) * 0.012
        if (t < 0.5) old(1, 0, 1 + e * 1.6, blur, e * 90)
        else this.drawLayer(next, 1, 0, 0, 1 + (1 - e) * 1.6, blur, (e - 1) * 90)
        return
      }
      case 'blur': {
        const blur = Math.sin(Math.PI * t) * 0.035
        old(1, 0, 1, blur)
        return this.drawLayer(next, e, 0, 0, 1, blur)
      }
      default:
        old()
        return this.drawLayer(next, e)
    }
  }

  private drawText(style: TextStyle, localUs: number, durationUs: number, opacity: number) {
    const { ctx, canvas } = this
    const size = (style.size / 100) * canvas.height
    const enter = ease(clamp(localUs / 0.7e6))
    const leave = style.animation === 'none' ? 1 : ease(clamp((durationUs - localUs) / 0.5e6))
    let spacing = style.letterSpacing
    let content = style.content
    let rise = 0
    if (style.animation === 'rise') rise = (1 - enter) * size * 0.8
    if (style.animation === 'tracking') spacing += ease(clamp(localUs / durationUs)) * 0.12
    if (style.animation === 'typewriter') {
      // Whole graphemes, so Sinhala conjuncts are never split while typing.
      const parts = [...new Intl.Segmenter(undefined, { granularity: 'grapheme' }).segment(content)].map((s) => s.segment)
      content = parts.slice(0, Math.ceil(parts.length * clamp(localUs / Math.min(2e6, durationUs * 0.6)))).join('')
    }
    ctx.globalAlpha = opacity * (style.animation === 'none' || style.animation === 'typewriter' ? 1 : enter) * leave
    ctx.font = `${style.weight} ${size}px ${FONT}`
    ctx.letterSpacing = `${spacing * size}px`
    ctx.textAlign = 'left'
    ctx.textBaseline = 'middle'
    const lines = content.split('\n').flatMap((l) => this.wrap(l, canvas.width * 0.88))
    const widths = lines.map((l) => ctx.measureText(l).width - spacing * size)
    const block = Math.max(...widths, 0)
    const lineHeight = size * 1.3
    const top = -(lineHeight * lines.length) / 2 + rise
    if (style.background && content.trim()) {
      ctx.fillStyle = 'rgba(8,14,26,0.72)'
      ctx.beginPath()
      ctx.roundRect(-block / 2 - size * 0.5, top - size * 0.2, block + size, lineHeight * lines.length + size * 0.4, size * 0.2)
      ctx.fill()
    } else {
      ctx.shadowColor = 'rgba(0,0,0,0.5)'
      ctx.shadowBlur = size * 0.16
      ctx.shadowOffsetY = size * 0.04
    }
    ctx.fillStyle = style.color
    lines.forEach((line, i) => {
      const x = style.align === 'left' ? -block / 2 : style.align === 'right' ? block / 2 - widths[i] : -widths[i] / 2
      ctx.fillText(line, x, top + lineHeight * (i + 0.5))
    })
  }

  private wrap(line: string, max: number): string[] {
    const out: string[] = []
    let current = ''
    for (const word of line.split(' ')) {
      const next = current ? `${current} ${word}` : word
      if (current && this.ctx.measureText(next).width > max) {
        out.push(current)
        current = word
      } else current = next
    }
    return [...out, current]
  }
}

function noiseTile() {
  const c = document.createElement('canvas')
  c.width = c.height = 256
  const g = c.getContext('2d')!
  const d = g.createImageData(256, 256)
  for (let i = 0; i < d.data.length; i += 4) {
    d.data[i] = d.data[i + 1] = d.data[i + 2] = Math.random() * 255
    d.data[i + 3] = 255
  }
  g.putImageData(d, 0, 0)
  return c
}

export const isNeutral = (props: Partial<Props> | undefined, keys: readonly (keyof Props)[]) =>
  keys.every((k) => (props?.[k] ?? defaults[k]) === defaults[k])
