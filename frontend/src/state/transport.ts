// Playback position lives outside React, so frames never trigger re-renders.
import { useSyncExternalStore } from 'react'

type Listener = () => void

class Transport {
  timeUs = 0
  playing = false
  endUs = 0
  private listeners = new Set<Listener>()
  private raf = 0
  private last = 0

  subscribe = (l: Listener) => {
    this.listeners.add(l)
    return () => void this.listeners.delete(l)
  }
  private emit = () => this.listeners.forEach((l) => l())

  seek = (us: number) => {
    this.timeUs = Math.max(0, Math.round(us))
    this.emit()
  }
  play = () => {
    if (this.playing || this.endUs <= 0) return
    if (this.timeUs >= this.endUs) this.timeUs = 0
    this.playing = true
    this.last = performance.now()
    this.raf = requestAnimationFrame(this.tick)
    this.emit()
  }
  pause = () => {
    if (!this.playing) return
    this.playing = false
    cancelAnimationFrame(this.raf)
    this.emit()
  }
  toggle = () => (this.playing ? this.pause() : this.play())

  private tick = (now: number) => {
    // A background tab stops ticking; resume from where it was, without a jump.
    this.timeUs += Math.max(0, Math.min(now - this.last, 250)) * 1000
    this.last = now
    if (this.timeUs >= this.endUs) {
      this.timeUs = this.endUs
      this.playing = false
    } else this.raf = requestAnimationFrame(this.tick)
    this.emit()
  }
}

export const transport = new Transport()
export const usePlaying = () => useSyncExternalStore(transport.subscribe, () => transport.playing)
/** Re-renders only when the selected primitive changes. */
export const useTransport = <T extends string | number | boolean>(select: (us: number) => T) =>
  useSyncExternalStore(transport.subscribe, () => select(transport.timeUs))
