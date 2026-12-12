import { Grid2x2, Maximize, Pause, Play, SkipBack, SkipForward, StepBack, StepForward } from 'lucide-react'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { IconButton, Menu, Button, Select, Tip } from '@/components/ui'
import { frameAt, frameTime } from '@/model/time'
import { useEditor } from '@/state/editor'
import { transport, usePlaying } from '@/state/transport'
import { customize, performanceOf, useUi } from '@/state/ui'
import { Timecode } from '@/timeline/Timeline'
import { Compositor } from './compositor'

const ASPECTS = [
  { value: '1920x1080', label: '16:9' },
  { value: '1080x1920', label: '9:16' },
  { value: '1080x1080', label: '1:1' },
  { value: '1080x1350', label: '4:5' },
  { value: '2560x1080', label: '21:9' },
]
const ZOOMS = ['fit', '25', '50', '75', '100', '150', '200']
const BACKDROPS = [['#000000', 'Black'], ['#ffffff', 'White'], ['#1c2430', 'Charcoal'], ['#00b140', 'Green']]

export function stepFrames(n: number) {
  const { settings } = useEditor.getState().project
  transport.pause()
  transport.seek(frameTime(settings, Math.max(0, frameAt(settings, transport.timeUs) + n)))
}

export function Preview() {
  const project = useEditor((s) => s.project)
  const { previewHeight, previewFps } = performanceOf(useUi())
  const safeAreas = useUi((s) => s.safeAreas)
  const backdrop = useUi((s) => s.backdrop)
  const playing = usePlaying()
  const stage = useRef<HTMLDivElement>(null)
  const canvas = useRef<HTMLCanvasElement>(null)
  const compositor = useRef<Compositor>(null)
  const [zoom, setZoom] = useState('fit')
  const [box, setBox] = useState({ w: 0, h: 0 })

  useEffect(() => {
    const c = new Compositor(canvas.current!)
    compositor.current = c
    return () => c.destroy()
  }, [])
  useEffect(() => compositor.current?.configure(project, previewHeight, previewFps, backdrop), [project, previewHeight, previewFps, backdrop])
  useLayoutEffect(() => {
    const el = stage.current!
    const observer = new ResizeObserver(() => setBox({ w: el.clientWidth, h: el.clientHeight }))
    observer.observe(el)
    return () => observer.disconnect()
  }, [])

  const { width, height } = project.settings
  const pad = document.fullscreenElement ? 0 : 24
  const scale = zoom === 'fit' ? Math.max(0, Math.min((box.w - pad) / width, (box.h - pad) / height)) : Number(zoom) / 100
  const aspect = `${width}x${height}`

  return (
    <section aria-label="Preview" className="@container flex min-h-0 min-w-0 flex-1 flex-col bg-bg">
      <div ref={stage} className="relative min-h-0 flex-1 overflow-auto bg-bg" onDoubleClick={transport.toggle}>
        <div className="flex min-h-full min-w-fit items-center justify-center">
          <div className="relative shrink-0 shadow-[0_0_0_1px_var(--line)]" style={{ width: width * scale, height: height * scale }}>
            <canvas ref={canvas} className="block size-full" role="img" aria-label="Video preview" />
            {safeAreas && (
              <div className="pointer-events-none absolute inset-0">
                <div className="absolute inset-[5%] border border-white/60" />
                <div className="absolute inset-[10%] border border-dashed border-white/60" />
                <div className="absolute top-1/2 left-1/2 h-px w-6 -translate-x-1/2 bg-white/60" />
                <div className="absolute top-1/2 left-1/2 h-6 w-px -translate-y-1/2 bg-white/60" />
              </div>
            )}
          </div>
        </div>
      </div>
      <div className="flex min-h-10 shrink-0 flex-wrap items-center gap-x-1 border-t border-line bg-panel px-2 py-1">
        <div className="flex min-w-0 flex-1 items-center gap-2 overflow-hidden whitespace-nowrap">
          <Timecode />
          <Tip label="Shown by the browser's own media decoders. It approximates the result; the native engine is not connected yet.">
            <span className="truncate rounded border border-warn/40 px-1.5 text-[11px] text-warn">Browser preview</span>
          </Tip>
        </div>
        <IconButton label="Go to start" shortcut="Home" onClick={() => transport.seek(0)}><SkipBack /></IconButton>
        <IconButton label="Previous frame" shortcut="←" onClick={() => stepFrames(-1)}><StepBack /></IconButton>
        <IconButton label={playing ? 'Pause' : 'Play'} shortcut="Space" variant="solid" className="mx-1 size-8 rounded-full" onClick={transport.toggle}>
          {playing ? <Pause /> : <Play />}
        </IconButton>
        <IconButton label="Next frame" shortcut="→" onClick={() => stepFrames(1)}><StepForward /></IconButton>
        <IconButton label="Go to end" shortcut="End" onClick={() => transport.seek(transport.endUs)}><SkipForward /></IconButton>
        <div className="flex min-w-0 flex-1 items-center justify-end gap-1 @max-[640px]:basis-full">
          <Select label="Preview zoom" className="w-16" value={zoom} onChange={setZoom} options={ZOOMS.map((z) => ({ value: z, label: z === 'fit' ? 'Fit' : `${z}%` }))} />
          <Select label="Preview resolution" className="w-17" value={String(previewHeight)} onChange={(v) => customize({ previewHeight: Number(v) })}
            options={[240, 360, 540, 720, 1080].map((h) => ({ value: String(h), label: `${h}p` }))} />
          <Select label="Aspect ratio" className="w-17" value={aspect}
            onChange={(v) => {
              const [w, h] = v.split('x').map(Number)
              void useEditor.getState().run([{ op: 'settings.update', params: { width: w, height: h } }], 'Change aspect ratio')
            }}
            options={ASPECTS.some((a) => a.value === aspect) ? ASPECTS : [...ASPECTS, { value: aspect, label: `${width}×${height}` }]} />
          <Menu align="end" trigger={<Button size="icon" aria-label="Canvas background"><span className="size-3.5 rounded-sm border border-faint" style={{ background: backdrop }} /></Button>}
            items={BACKDROPS.map(([value, label]) => ({ label, checked: backdrop === value, onSelect: () => useUi.setState({ backdrop: value }) }))} />
          <IconButton label="Safe areas" shortcut="G" active={safeAreas} onClick={() => useUi.setState({ safeAreas: !safeAreas })}><Grid2x2 /></IconButton>
          <IconButton label="Fullscreen" shortcut="F" onClick={() => void toggleFullscreen()} ><Maximize /></IconButton>
        </div>
      </div>
    </section>
  )
}

export async function toggleFullscreen() {
  if (document.fullscreenElement) return document.exitFullscreen()
  await document.querySelector('section[aria-label="Preview"]')?.requestFullscreen()
}
