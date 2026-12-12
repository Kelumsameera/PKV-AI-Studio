import {
  ArrowLeftToLine, ArrowRightToLine, AudioLines, Captions, Copy, Eye, EyeOff, Film, Layers, Lock, Magnet, Maximize2, Minus, Plus, Scissors, Trash2, Type, Unlock,
  Volume2, VolumeX,
} from 'lucide-react'
import { memo, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type DragEvent, type PointerEvent, type ReactNode } from 'react'
import { Button, cn, ContextMenu, IconButton, Menu, Slider, type MenuEntry } from '@/components/ui'
import { endOf, findClip, fit, projectEnd, snapFrame, speedOf, timecode } from '@/model/time'
import type { Clip, Project, Track, TrackKind } from '@/model/types'
import { TRANSITIONS } from '@/model/catalog'
import { addAdjustment, applyTransition, copySelected, deleteSelected, duplicateSelected, paste, splitAtPlayhead, trimToPlayhead } from '@/state/commands'
import { dropOnTimeline } from '@/state/drag'
import { useEditor } from '@/state/editor'
import { transport, usePlaying, useTransport } from '@/state/transport'
import { performanceOf, useUi } from '@/state/ui'
import { drawTimeline, palette, rowsHeight, rowsOf, RULER_H, type Ghost, type Row } from './draw'
import { onMediaCache } from './mediaCache'

const HEADER_W = 168
const EDGE = 7
const ZOOM = { min: 2, max: 400 }

const KIND_ICON: Record<TrackKind, ReactNode> = {
  video: <Film />, audio: <AudioLines />, text: <Type />, caption: <Captions />, adjustment: <Layers />,
}

type Drag =
  | { mode: 'scrub' }
  | { mode: 'move' | 'start' | 'end'; clip: Clip; track: Track; x: number; moved: boolean; ghost?: Ghost; snapUs?: number }

export function Timeline() {
  const project = useEditor((s) => s.project)
  const selection = useEditor((s) => s.selection)
  const run = useEditor((s) => s.run)
  const select = useEditor((s) => s.select)
  const zoom = useUi((s) => s.zoom)
  const snapping = useUi((s) => s.snapping)
  const theme = useUi((s) => s.theme)
  const perf = performanceOf(useUi())
  const rows = useMemo(() => rowsOf(project), [project])
  const scroller = useRef<HTMLDivElement>(null)
  const canvas = useRef<HTMLCanvasElement>(null)
  const playhead = useRef<HTMLDivElement>(null)
  const headers = useRef<HTMLDivElement>(null)
  const drag = useRef<Drag>(null)
  const colors = useRef(palette())
  const frame = useRef(0)
  const [size, setSize] = useState({ width: 0, height: 0 })

  const contentW = (projectEnd(project) / 1e6) * zoom + size.width * 0.5
  const contentH = rowsHeight(rows) + RULER_H + 8

  const placePlayhead = useCallback(() => {
    const [line, sc] = [playhead.current, scroller.current]
    if (!line || !sc) return
    const x = (transport.timeUs / 1e6) * useUi.getState().zoom - sc.scrollLeft
    line.style.transform = `translateX(${x}px)`
    line.style.visibility = x < -1 || x > sc.clientWidth ? 'hidden' : 'visible'
  }, [])

  const draw = useCallback(() => {
    cancelAnimationFrame(frame.current)
    frame.current = requestAnimationFrame(() => {
      const [c, sc] = [canvas.current, scroller.current]
      const ctx = c?.getContext('2d', { alpha: false })
      if (!ctx || !sc) return
      const ratio = devicePixelRatio
      const [w, h] = [sc.clientWidth, sc.clientHeight]
      if (c!.width !== Math.round(w * ratio) || c!.height !== Math.round(h * ratio)) {
        c!.width = Math.round(w * ratio)
        c!.height = Math.round(h * ratio)
      }
      ctx.setTransform(ratio, 0, 0, ratio, 0, 0)
      const d = drag.current
      drawTimeline(ctx, {
        project, rows, selection, colors: colors.current, showThumbs: perf.thumbnails, showWaves: perf.waveforms,
        view: { width: w, height: h, scrollX: sc.scrollLeft, scrollY: sc.scrollTop, zoom },
        ghost: d && d.mode !== 'scrub' ? d.ghost : undefined, snapUs: d && d.mode !== 'scrub' ? d.snapUs : undefined,
      })
      if (headers.current) headers.current.style.transform = `translateY(${-sc.scrollTop}px)`
      placePlayhead()
    })
  }, [project, rows, selection, zoom, perf.thumbnails, perf.waveforms, placePlayhead])

  useLayoutEffect(() => {
    const sc = scroller.current!
    const observer = new ResizeObserver(() => setSize({ width: sc.clientWidth, height: sc.clientHeight }))
    observer.observe(sc)
    return () => observer.disconnect()
  }, [])
  useLayoutEffect(() => {
    colors.current = palette()
    draw()
  }, [draw, size, theme])
  useEffect(() => onMediaCache(draw), [draw])
  useEffect(
    () =>
      transport.subscribe(() => {
        const sc = scroller.current
        if (sc && transport.playing) {
          const x = (transport.timeUs / 1e6) * useUi.getState().zoom
          if (x > sc.scrollLeft + sc.clientWidth - 24 || x < sc.scrollLeft) sc.scrollLeft = Math.max(0, x - 80)
        }
        placePlayhead()
      }),
    [placePlayhead],
  )

  /** Zooms around a fixed horizontal position, by default the playhead. */
  const zoomTo = useCallback((next: number, anchorX?: number) => {
    const sc = scroller.current!
    const old = useUi.getState().zoom
    const value = Math.min(ZOOM.max, Math.max(ZOOM.min, next))
    const head = (transport.timeUs / 1e6) * old - sc.scrollLeft
    const anchor = anchorX ?? (head >= 0 && head <= sc.clientWidth ? head : sc.clientWidth / 2)
    const at = (sc.scrollLeft + anchor) / old
    useUi.setState({ zoom: value })
    requestAnimationFrame(() => void (sc.scrollLeft = at * value - anchor))
  }, [])

  useEffect(() => {
    const sc = scroller.current!
    // Registered directly because React's wheel listeners cannot prevent page zoom.
    const onWheel = (e: WheelEvent) => {
      if (e.ctrlKey || e.metaKey) {
        e.preventDefault()
        zoomTo(useUi.getState().zoom * Math.exp(-e.deltaY * 0.0022), e.clientX - sc.getBoundingClientRect().left)
      } else if (e.altKey) {
        e.preventDefault()
        sc.scrollLeft += e.deltaY
      }
    }
    sc.addEventListener('wheel', onWheel, { passive: false })
    return () => sc.removeEventListener('wheel', onWheel)
  }, [zoomTo])

  const locate = (e: { clientX: number; clientY: number }) => {
    const sc = scroller.current!
    const r = sc.getBoundingClientRect()
    const y = e.clientY - r.top
    const us = Math.max(0, ((e.clientX - r.left + sc.scrollLeft) / zoom) * 1e6)
    const row = y < RULER_H ? undefined : rows.find((o) => y - RULER_H + sc.scrollTop < o.top + o.height)
    return { us, y, row, ruler: y < RULER_H }
  }
  const hit = (us: number, row?: Row) => {
    const reach = (EDGE / zoom) * 1e6
    const clip = row?.track.clips.find((c) => us >= c.startUs && us < endOf(c))
    if (!row || !clip) return
    const wide = (clip.durationUs / 1e6) * zoom > 24
    const mode = wide && us - clip.startUs < reach ? 'start' : wide && endOf(clip) - us < reach ? 'end' : 'move'
    return { clip, track: row.track, mode } as const
  }

  /** Nearest snap target for any of the given edges, as an offset to apply. */
  const snapOffset = (edges: number[], ignore: string) => {
    if (!snapping) return
    const reach = (8 / zoom) * 1e6
    const points = [0, transport.timeUs]
    for (const t of project.tracks) for (const c of t.clips) if (c.id !== ignore) points.push(c.startUs, endOf(c))
    let best: { by: number; at: number } | undefined
    for (const edge of edges) for (const at of points) {
      const by = at - edge
      if (Math.abs(by) < reach && (!best || Math.abs(by) < Math.abs(best.by))) best = { by, at }
    }
    return best
  }

  const onPointerDown = (e: PointerEvent) => {
    const { us, row, ruler } = locate(e)
    const found = hit(us, row)
    if (e.button === 2) {
      if (found && !selection.includes(found.clip.id)) select([found.clip.id])
      else if (!found) select([])
      return
    }
    if (e.button !== 0) return
    e.currentTarget.setPointerCapture(e.pointerId)
    if (ruler || !found) {
      if (!ruler) select([])
      transport.pause()
      transport.seek(snapFrame(project.settings, us))
      drag.current = { mode: 'scrub' }
      return
    }
    const { clip, track, mode } = found
    if (e.ctrlKey || e.shiftKey) {
      select(selection.includes(clip.id) ? selection.filter((id) => id !== clip.id) : [...selection, clip.id])
      return
    }
    if (!selection.includes(clip.id)) select([clip.id])
    if (!track.locked) drag.current = { mode, clip, track, x: e.clientX, moved: false }
  }

  const onPointerMove = (e: PointerEvent) => {
    const d = drag.current
    const { us, row, ruler } = locate(e)
    if (!d) {
      const found = ruler ? undefined : hit(us, row)
      canvas.current!.style.cursor = !found || found.track.locked ? 'default' : found.mode === 'move' ? 'grab' : 'ew-resize'
      return
    }
    if (d.mode === 'scrub') return transport.seek(snapFrame(project.settings, us))
    if (!d.moved && Math.abs(e.clientX - d.x) < 3 && (!row || row.track.id === d.track.id)) return
    d.moved = true
    const delta = ((e.clientX - d.x) / zoom) * 1e6
    d.snapUs = undefined
    if (d.mode === 'move') {
      canvas.current!.style.cursor = 'grabbing'
      const target = row && row.track.kind === d.track.kind && !row.track.locked ? row.track : d.track
      let want = Math.max(0, d.clip.startUs + delta)
      const snap = snapOffset([want, want + d.clip.durationUs], d.clip.id)
      if (snap) want += snap.by
      const startUs = fit(target, d.clip.durationUs, want, d.clip.id)
      if (snap && startUs === want) d.snapUs = snap.at
      d.ghost = { clip: { ...d.clip, startUs }, trackId: target.id, valid: true }
    } else {
      d.ghost = { clip: trimmed(project, d.track, d.clip, d.mode, delta, snapOffset, (at) => void (d.snapUs = at)), trackId: d.track.id, valid: true }
    }
    draw()
  }

  const finish = async (cancel: boolean) => {
    const d = drag.current
    if (!d) return
    if (d.mode === 'scrub' || !d.ghost || cancel) {
      drag.current = null
      return draw()
    }
    const { clip, trackId } = d.ghost
    const label = d.mode === 'move' ? 'Move clip' : 'Trim clip'
    const params =
      d.mode === 'move'
        ? { clipId: clip.id, startUs: Math.round(clip.startUs), ...(trackId !== d.track.id && { trackId }) }
        : { clipId: clip.id, edge: d.mode, toUs: Math.round(d.mode === 'start' ? clip.startUs : endOf(clip)) }
    const changed = trackId !== d.track.id || clip.startUs !== d.clip.startUs || clip.durationUs !== d.clip.durationUs
    // The ghost stays visible until the edit lands, so the clip never flickers back.
    if (changed) await run([{ op: d.mode === 'move' ? 'clip.move' : 'clip.trim', params }], label)
    if (drag.current === d) drag.current = null
    draw()
  }

  const onDrop = (e: DragEvent) => {
    e.preventDefault()
    const { us, row } = locate(e)
    const onClip = hit(us, row)
    if (e.dataTransfer.files.length) return void useEditor.getState().importFiles([...e.dataTransfer.files])
    void dropOnTimeline(snapFrame(project.settings, us), row?.track.id, onClip?.clip.id)
  }

  const one = selection.length === 1 ? findClip(project, selection[0]) : undefined
  const none = !selection.length
  const menu: MenuEntry[] = [
    { label: 'Split at playhead', shortcut: 'S', icon: <Scissors />, onSelect: splitAtPlayhead },
    { label: 'Trim start to playhead', shortcut: 'Q', icon: <ArrowLeftToLine />, disabled: none, onSelect: () => trimToPlayhead('start') },
    { label: 'Trim end to playhead', shortcut: 'W', icon: <ArrowRightToLine />, disabled: none, onSelect: () => trimToPlayhead('end') },
    '-',
    { label: 'Copy', shortcut: 'Ctrl+C', disabled: none, onSelect: copySelected },
    { label: 'Paste at playhead', shortcut: 'Ctrl+V', onSelect: () => void paste() },
    { label: 'Duplicate', shortcut: 'Ctrl+D', icon: <Copy />, disabled: none, onSelect: () => void duplicateSelected() },
    '-',
    ...(one?.track.kind === 'video'
      ? ([
          ...TRANSITIONS.slice(0, 3).map((t) => ({ label: `Transition: ${t.name}`, checked: one.clip.transition?.type === t.id, onSelect: () => void applyTransition(t.id) })),
          { label: 'Remove transition', disabled: !one.clip.transition, onSelect: () => void applyTransition(undefined) },
          '-',
        ] as MenuEntry[])
      : []),
    { label: 'Delete', shortcut: 'Del', icon: <Trash2 />, disabled: none, onSelect: () => deleteSelected() },
    { label: 'Ripple delete', shortcut: 'Shift+Del', disabled: none, onSelect: () => deleteSelected(true) },
  ]

  return (
    <section aria-label="Timeline" className="flex min-h-0 min-w-0 flex-1 flex-col bg-panel">
      <TimelineBar onZoom={zoomTo} onFit={() => {
        const end = projectEnd(project) / 1e6
        if (end) useUi.setState({ zoom: Math.min(ZOOM.max, Math.max(ZOOM.min, (size.width - 40) / end)) })
        scroller.current!.scrollLeft = 0
      }} />
      <div className="flex min-h-0 flex-1">
        <div className="relative shrink-0 overflow-hidden border-r border-line" style={{ width: HEADER_W }}>
          <div ref={headers} style={{ paddingTop: RULER_H }}>
            {rows.map((r) => (
              <TrackHeader key={r.track.id} track={r.track} height={r.height} />
            ))}
          </div>
          <div className="absolute inset-x-0 top-0 flex items-center border-b border-line bg-panel px-2 text-[11px] text-dim" style={{ height: RULER_H }}>
            <span className="flex-1">Tracks</span>
            <Menu
              trigger={<Button size="small" aria-label="Add track"><Plus /></Button>}
              items={(['video', 'audio', 'text', 'caption', 'adjustment'] as const).map((kind) => ({
                label: `Add ${kind} track`, icon: KIND_ICON[kind],
                onSelect: () => void run([{ op: 'track.add', params: { kind, name: `${kind[0].toUpperCase()}${kind.slice(1)} ${project.tracks.filter((t) => t.kind === kind).length + 1}` } }], `Add ${kind} track`),
              }))}
            />
          </div>
        </div>
        <ContextMenu items={menu}>
          <div
            ref={scroller}
            className="min-w-0 flex-1 overflow-auto"
            onScroll={draw}
            onDragOver={(e) => {
              e.preventDefault()
              e.dataTransfer.dropEffect = 'copy'
            }}
            onDrop={onDrop}
          >
            <div style={{ width: contentW, height: Math.max(contentH, size.height) }}>
              <div className="sticky top-0 left-0 overflow-hidden" style={{ width: size.width, height: size.height }}>
                <canvas
                  ref={canvas}
                  role="img"
                  aria-label={`Timeline with ${project.tracks.length} tracks. Use the keyboard shortcuts to navigate and edit.`}
                  style={{ width: size.width, height: size.height, touchAction: 'none' }}
                  onPointerDown={onPointerDown}
                  onPointerMove={onPointerMove}
                  onPointerUp={() => void finish(false)}
                  onPointerCancel={() => void finish(true)}
                  onDoubleClick={(e) => {
                    const { us, row } = locate(e)
                    const found = hit(us, row)
                    if (found) transport.seek(found.clip.startUs)
                  }}
                />
                <div ref={playhead} className="pointer-events-none absolute top-0 left-0 h-full w-px bg-danger">
                  <div className="absolute top-2.5 -left-[5px] h-3.5 w-[11px] bg-danger [clip-path:polygon(0_0,100%_0,100%_55%,50%_100%,0_55%)]" />
                </div>
              </div>
            </div>
          </div>
        </ContextMenu>
      </div>
    </section>
  )
}

/** The clip with one edge dragged, kept within its neighbours and source media. */
function trimmed(
  p: Project, track: Track, clip: Clip, edge: 'start' | 'end', delta: number,
  snapOffset: (edges: number[], ignore: string) => { by: number; at: number } | undefined, onSnap: (at: number) => void,
): Clip {
  const asset = p.assets.find((a) => a.id === clip.assetId)
  const timed = asset?.kind === 'video' || asset?.kind === 'audio'
  const speed = speedOf(clip)
  const frame = (p.settings.fps.den / p.settings.fps.num) * 1e6
  const others = track.clips.filter((c) => c.id !== clip.id)
  const end = endOf(clip)
  let at = (edge === 'start' ? clip.startUs : end) + delta
  const snap = snapOffset([at], clip.id)
  if (snap) at += snap.by
  const wanted = at
  if (edge === 'start') {
    const floor = Math.max(0, ...others.filter((c) => endOf(c) <= clip.startUs).map(endOf), timed ? clip.startUs - clip.sourceStartUs / speed : 0)
    at = Math.min(end - frame, Math.max(floor, at))
    if (track.kind !== 'audio') at = snapFrame(p.settings, at)
    if (at < floor) at += frame
  } else {
    const next = Math.min(...others.filter((c) => c.startUs >= end).map((c) => c.startUs))
    const media = timed ? clip.startUs + (asset.durationUs - clip.sourceStartUs) / speed : Infinity
    at = Math.max(clip.startUs + frame, Math.min(next, media, at))
    if (track.kind !== 'audio') at = snapFrame(p.settings, at)
    if (at > Math.min(next, media)) at -= frame
  }
  if (snap && Math.abs(at - wanted) < frame) onSnap(snap.at)
  if (edge === 'end') return { ...clip, durationUs: at - clip.startUs }
  return { ...clip, startUs: at, durationUs: end - at, sourceStartUs: Math.max(0, clip.sourceStartUs + (at - clip.startUs) * speed) }
}

const TrackHeader = memo(({ track, height }: { track: Track; height: number }) => {
  const run = useEditor((s) => s.run)
  const set = (change: Partial<Track>, label: string) => void run([{ op: 'track.update', params: { trackId: track.id, ...change } }], label)
  const name = track.name || track.kind
  return (
    <ContextMenu
      items={[
        { label: 'Solo', checked: !!track.solo, onSelect: () => set({ solo: !track.solo }, 'Solo track') },
        { label: 'Locked', checked: !!track.locked, onSelect: () => set({ locked: !track.locked }, 'Lock track') },
        '-',
        { label: 'Delete track', icon: <Trash2 />, disabled: track.locked, onSelect: () => void run([{ op: 'track.delete', params: { trackId: track.id } }], 'Delete track') },
      ]}
    >
      <div className="flex items-center gap-1 border-b border-bg pr-1 pl-2" style={{ height }}>
        <span className="text-faint [&_svg]:size-3.5">{KIND_ICON[track.kind]}</span>
        <span className={cn('min-w-0 flex-1 truncate', track.hidden && 'text-faint line-through')} title={name}>{name}</span>
        {(track.kind === 'audio' || track.kind === 'video') && (
          <>
            <IconButton size="small" className="w-5 font-mono text-[10px]" label={`Solo ${name}`} active={!!track.solo} onClick={() => set({ solo: !track.solo }, 'Solo track')}>S</IconButton>
            <IconButton size="small" className="w-5" label={track.muted ? `Unmute ${name}` : `Mute ${name}`} active={!!track.muted} onClick={() => set({ muted: !track.muted }, 'Mute track')}>
              {track.muted ? <VolumeX /> : <Volume2 />}
            </IconButton>
          </>
        )}
        {track.kind !== 'audio' && (
          <IconButton size="small" className="w-5" label={track.hidden ? `Show ${name}` : `Hide ${name}`} active={!!track.hidden} onClick={() => set({ hidden: !track.hidden }, 'Change track visibility')}>
            {track.hidden ? <EyeOff /> : <Eye />}
          </IconButton>
        )}
        <IconButton size="small" className="w-5" label={track.locked ? `Unlock ${name}` : `Lock ${name}`} active={!!track.locked} onClick={() => set({ locked: !track.locked }, 'Lock track')}>
          {track.locked ? <Lock /> : <Unlock />}
        </IconButton>
      </div>
    </ContextMenu>
  )
})

function TimelineBar({ onZoom, onFit }: { onZoom: (z: number) => void; onFit: () => void }) {
  const zoom = useUi((s) => s.zoom)
  const snapping = useUi((s) => s.snapping)
  const none = useEditor((s) => !s.selection.length)
  return (
    <div className="flex h-9 shrink-0 items-center gap-0.5 border-b border-line px-2">
      <IconButton label="Split at playhead" shortcut="S" onClick={splitAtPlayhead}><Scissors /></IconButton>
      <IconButton label="Trim start to playhead" shortcut="Q" disabled={none} onClick={() => trimToPlayhead('start')}><ArrowLeftToLine /></IconButton>
      <IconButton label="Trim end to playhead" shortcut="W" disabled={none} onClick={() => trimToPlayhead('end')}><ArrowRightToLine /></IconButton>
      <IconButton label="Duplicate" shortcut="Ctrl+D" disabled={none} onClick={() => void duplicateSelected()}><Copy /></IconButton>
      <IconButton label="Delete" shortcut="Del" disabled={none} onClick={() => deleteSelected()}><Trash2 /></IconButton>
      <div className="mx-1.5 h-4 w-px bg-line" />
      <IconButton label="Add adjustment layer" onClick={() => void addAdjustment()}><Layers /></IconButton>
      <IconButton label="Snapping" shortcut="N" active={snapping} onClick={() => useUi.setState({ snapping: !snapping })}><Magnet /></IconButton>
      <div className="flex-1" />
      <IconButton label="Zoom out" shortcut="-" onClick={() => onZoom(zoom / 1.4)}><Minus /></IconButton>
      <Slider label="Timeline zoom" className="max-w-28" min={Math.log(ZOOM.min)} max={Math.log(ZOOM.max)} step={0.02} value={Math.log(zoom)} onChange={(v) => onZoom(Math.exp(v))} />
      <IconButton label="Zoom in" shortcut="=" onClick={() => onZoom(zoom * 1.4)}><Plus /></IconButton>
      <IconButton label="Fit timeline" shortcut="Shift+Z" onClick={onFit} id="timeline-fit"><Maximize2 /></IconButton>
    </div>
  )
}

/** The playhead position, updated without re-rendering its parent. */
export function Timecode() {
  const settings = useEditor((s) => s.project.settings)
  const end = useEditor((s) => projectEnd(s.project))
  const now = useTransport((us) => timecode(settings, us))
  usePlaying()
  return (
    <span className="selectable font-mono text-[12px] tabular-nums">
      <span className="text-accent">{now}</span> <span className="text-faint">/ {timecode(settings, end)}</span>
    </span>
  )
}
