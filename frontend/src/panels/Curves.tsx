import { ChevronLeft, ChevronRight, ClipboardPaste, Copy, Trash2 } from 'lucide-react'
import { useRef, useState, type PointerEvent } from 'react'
import { Button, IconButton, Select } from '@/components/ui'
import { CURVES, propName } from '@/model/catalog'
import { bezierOf, propAt } from '@/model/time'
import { propLimits, type Clip, type Keyframe, type Keys, type NumericProp, type RampPoint } from '@/model/types'
import { useEditor } from '@/state/editor'
import { transport, useTransport } from '@/state/transport'

const [W, H, PAD] = [264, 104, 8]
const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v))

/** Follows the pointer in drawing coordinates until it is released. */
function useDrag(move: (x: number, y: number, id: number) => void) {
  const svg = useRef<SVGSVGElement>(null)
  const active = useRef<number>(undefined)
  const stop = () => void (active.current = undefined)
  return {
    svg,
    start: (id: number) => (e: PointerEvent) => {
      active.current = id
      svg.current!.setPointerCapture(e.pointerId)
    },
    handlers: {
      onPointerMove: (e: PointerEvent) => {
        if (active.current === undefined) return
        const r = svg.current!.getBoundingClientRect()
        move(((e.clientX - r.left) / r.width) * W, ((e.clientY - r.top) / r.height) * H, active.current)
      },
      onPointerUp: stop,
      onPointerCancel: stop,
    },
  }
}

const frame = 'block w-full touch-none rounded border border-line bg-bg'
const path = (f: (u: number) => number) => Array.from({ length: 97 }, (_, i) => `${i ? 'L' : 'M'}${((i / 96) * W).toFixed(1)} ${f(i / 96).toFixed(1)}`).join('')

// --- Speed ramps --------------------------------------------------------------

const [LOW, HIGH] = [Math.log(0.1), Math.log(10)]
const rampY = (speed: number) => PAD + (1 - (Math.log(clamp(speed, 0.1, 10)) - LOW) / (HIGH - LOW)) * (H - PAD * 2)
const speedAtY = (y: number) => Math.exp(LOW + (1 - (y - PAD) / (H - PAD * 2)) * (HIGH - LOW))

export function RampEditor({ points, onChange }: { points: RampPoint[]; onChange: (p: RampPoint[]) => void }) {
  const set = (i: number, at: number, speed: number) => {
    const edge = i === 0 || i === points.length - 1
    const place = edge ? points[i].at : clamp(at, points[i - 1].at + 0.01, points[i + 1].at - 0.01)
    onChange(points.map((p, k) => (k === i ? { at: Math.round(place * 1000) / 1000, speed: Math.round(clamp(speed, 0.1, 10) * 100) / 100 } : p)))
  }
  const drag = useDrag((x, y, i) => set(i, x / W, speedAtY(y)))
  const line = (u: number) => {
    const i = points.findIndex((p) => u <= p.at)
    if (i <= 0) return rampY(points.at(i)!.speed)
    const [a, b] = [points[i - 1], points[i]]
    return rampY(a.speed + ((b.speed - a.speed) * (u - a.at)) / (b.at - a.at))
  }
  return (
    <svg ref={drag.svg} viewBox={`0 0 ${W} ${H}`} className={frame} role="group" aria-label="Speed ramp curve" {...drag.handlers}
      onDoubleClick={(e) => {
        const r = e.currentTarget.getBoundingClientRect()
        const at = Math.round(((e.clientX - r.left) / r.width) * 1000) / 1000
        const speed = Math.round(clamp(speedAtY(((e.clientY - r.top) / r.height) * H), 0.1, 10) * 100) / 100
        const near = points.findIndex((p) => Math.abs(p.at - at) < 0.03)
        if (near > 0 && near < points.length - 1) onChange(points.filter((_, i) => i !== near))
        else if (near < 0 && points.length < 32) onChange([...points, { at, speed }].sort((a, b) => a.at - b.at))
      }}>
      <line x1={0} x2={W} y1={rampY(1)} y2={rampY(1)} stroke="var(--line)" strokeDasharray="3 3" />
      <path d={path(line)} fill="none" stroke="var(--teal)" strokeWidth={1.5} />
      {points.map((p, i) => (
        <circle key={i} cx={clamp(p.at * W, 6, W - 6)} cy={rampY(p.speed)} r={5} fill="var(--panel)" stroke="var(--teal)" strokeWidth={2}
          tabIndex={0} role="slider" aria-label={`Ramp point ${i + 1}`} aria-valuenow={p.speed} aria-valuetext={`${p.speed} times`} className="cursor-grab outline-none focus-visible:fill-teal"
          onPointerDown={drag.start(i)}
          onKeyDown={(e) => {
            const dx = { ArrowLeft: -0.01, ArrowRight: 0.01 }[e.key] ?? 0
            const by = { ArrowUp: 1.1, ArrowDown: 1 / 1.1 }[e.key] ?? 1
            if (!dx && by === 1) return
            e.preventDefault()
            set(i, p.at + dx, p.speed * by)
          }} />
      ))}
    </svg>
  )
}

// --- Keyframes ----------------------------------------------------------------

const EASINGS: { value: string; label: string }[] = [
  { value: 'smooth', label: 'Smooth' }, { value: 'linear', label: 'Linear' }, { value: 'in', label: 'Ease in' }, { value: 'out', label: 'Ease out' },
  { value: 'hold', label: 'Hold' }, ...CURVES,
]
let copied: Keys | undefined

function pasteKeys() {
  const { project, selection, run } = useEditor.getState()
  const targets = project.tracks.flatMap((t) => (t.locked ? [] : t.clips.filter((c) => selection.includes(c.id))))
  void run(targets.map((c) => ({ op: 'clip.update', params: { clipId: c.id, keys: { ...c.keys, ...copied } } })), 'Paste keyframes')
}
const PasteButton = () => <IconButton size="small" label="Paste keyframes onto the selected clips" disabled={!copied} onClick={pasteKeys}><ClipboardPaste /></IconButton>

type Update = (keys: Keys, label: string, merge?: string) => void

export function KeyframeEditor({ clip, update }: { clip: Clip; update: Update }) {
  const names = Object.keys(clip.keys ?? {}) as NumericProp[]
  const [wanted, setWanted] = useState<NumericProp>()
  const prop = wanted && names.includes(wanted) ? wanted : names[0]
  if (!prop) {
    return <div className="flex items-start gap-2 text-dim"><p className="flex-1">No keyframes yet. Use a camera move, or the diamond beside any property.</p><PasteButton /></div>
  }
  return <Graph key={prop} clip={clip} prop={prop} names={names} onProp={setWanted} update={update} />
}

function Graph({ clip, prop, names, onProp, update }: { clip: Clip; prop: NumericProp; names: NumericProp[]; onProp: (p: NumericProp) => void; update: Update }) {
  const [chosen, setChosen] = useState(0)
  const [, refresh] = useState(0)
  const keys = clip.keys![prop]!
  const at = Math.min(chosen, keys.length - 1)
  const key = keys[at]
  const playhead = useTransport((us) => Math.round(clamp((us - clip.startUs) / clip.durationUs, -0.1, 1.1) * W))

  const values = keys.map((k) => k.value)
  const spread = Math.max(...values) - Math.min(...values)
  const margin = spread ? spread * 0.25 : Math.max(5, Math.abs(values[0]) * 0.1)
  // The scale holds still while a point is dragged.
  const held = useRef<[number, number]>(undefined)
  const [low, high] = held.current ?? [Math.min(...values) - margin, Math.max(...values) + margin]
  const y = (v: number) => PAD + (1 - (v - low) / (high - low)) * (H - PAD * 2)
  const write = (list: Keyframe[], label: string, merge?: string) => update({ ...clip.keys, [prop]: list }, label, merge && `${clip.id}-${prop}-${merge}`)
  const change = (i: number, next: Partial<Keyframe>, label: string, merge?: string) => write(keys.map((k, n) => (n === i ? { ...k, ...next } : k)), label, merge)
  const drag = useDrag((px, py, i) => {
    const time = Math.round(clamp((px / W) * clip.durationUs, (keys[i - 1]?.atUs ?? -1000) + 1000, (keys[i + 1]?.atUs ?? clip.durationUs + 1000) - 1000))
    const value = clamp(clamp(low + (1 - (py - PAD) / (H - PAD * 2)) * (high - low), low, high), ...propLimits(prop))
    change(i, { atUs: time, value: Math.round(value * 10) / 10 }, 'Move keyframe', `drag-${i}`)
  })
  const go = (i: number) => {
    setChosen(i)
    transport.seek(clip.startUs + clamp(keys[i].atUs, 0, clip.durationUs - 1))
  }
  const step = (by: -1 | 1) => {
    const now = transport.timeUs - clip.startUs
    const i = by > 0 ? keys.findIndex((k) => k.atUs > now + 1000) : keys.findLastIndex((k) => k.atUs < now - 1000)
    if (i >= 0) go(i)
  }
  const remove = () => {
    const left = keys.filter((_, i) => i !== at)
    const { [prop]: _, ...rest } = clip.keys ?? {}
    update(left.length ? { ...rest, [prop]: left } : rest, 'Delete keyframe')
  }
  const ease = (v: string) => change(at, { ease: v === 'smooth' ? undefined : (v as Keyframe['ease']) }, 'Change easing')
  const bezier = key.ease?.startsWith('cubic') ? bezierOf(key.ease) : undefined
  const listed = EASINGS.some((e) => e.value === (key.ease ?? 'smooth'))

  return (
    <div className="space-y-1.5">
      <div className="flex items-center gap-0.5">
        <Select label="Animated property" className="min-w-0 flex-1" value={prop} onChange={(v) => onProp(v as NumericProp)} options={names.map((n) => ({ value: n, label: propName(n) }))} />
        <IconButton size="small" label="Previous keyframe" onClick={() => step(-1)}><ChevronLeft /></IconButton>
        <IconButton size="small" label="Next keyframe" onClick={() => step(1)}><ChevronRight /></IconButton>
        <IconButton size="small" label="Copy all keyframes" onClick={() => { copied = clip.keys; refresh((n) => n + 1) }}><Copy /></IconButton>
        <PasteButton />
        <IconButton size="small" label="Delete this keyframe" onClick={remove}><Trash2 /></IconButton>
      </div>
      <svg ref={drag.svg} viewBox={`0 0 ${W} ${H}`} className={frame} role="group" aria-label={`${propName(prop)} curve`} {...drag.handlers}
        onPointerUp={() => { drag.handlers.onPointerUp(); held.current = undefined; refresh((n) => n + 1) }}>
        <path d={path((u) => clamp(y(propAt(clip, prop, u * clip.durationUs)), -40, H + 40))} fill="none" stroke="var(--accent)" strokeWidth={1.5} />
        <line x1={playhead} x2={playhead} y1={0} y2={H} stroke="var(--danger)" />
        {keys.map((k, i) => (
          <circle key={i} cx={clamp((k.atUs / clip.durationUs) * W, 6, W - 6)} cy={y(k.value)} r={i === at ? 5.5 : 4.5} fill={i === at ? 'var(--warn)' : 'var(--panel)'} stroke="var(--warn)" strokeWidth={2}
            tabIndex={0} role="button" aria-label={`${propName(prop)} keyframe ${i + 1}, ${k.value}`} className="cursor-grab outline-none focus-visible:stroke-[3]"
            onFocus={() => setChosen(i)}
            onPointerDown={(e) => { setChosen(i); held.current = [low, high]; drag.start(i)(e) }}
            onKeyDown={(e) => e.key === 'Enter' && go(i)} />
        ))}
      </svg>
      <div className="flex items-center gap-2">
        <span className="shrink-0 text-dim">Key {at + 1}: {key.value}</span>
        <Select label="Easing to the next keyframe" className="min-w-0 flex-1" value={key.ease ?? 'smooth'} onChange={ease} options={listed ? EASINGS : [...EASINGS, { value: key.ease!, label: 'Custom curve' }]} />
      </div>
      {bezier ? <BezierEditor value={bezier} onChange={(v) => change(at, { ease: `cubic-bezier(${v.join(',')})` }, 'Change curve', `curve-${at}`)} />
        : at < keys.length - 1 && <Button className="w-full" variant="outline" onClick={() => ease('cubic-bezier(0.42,0,0.58,1)')}>Shape this curve by hand</Button>}
    </div>
  )
}

/** The two handles of a Bezier curve from bottom left to top right. */
function BezierEditor({ value: [x1, y1, x2, y2], onChange }: { value: number[]; onChange: (v: number[]) => void }) {
  const [left, side, floor] = [W / 2 - 32, 64, H - 20]
  const px = (v: number) => left + v * side
  const py = (v: number) => floor - v * side
  const move = (i: number, x: number, y: number) => {
    const v = [clamp(x, 0, 1), clamp(y, -0.6, 1.6)].map((n) => Math.round(n * 100) / 100)
    onChange(i ? [x1, y1, ...v] : [...v, x2, y2])
  }
  const drag = useDrag((x, y, i) => move(i, (x - left) / side, (floor - y) / side))
  return (
    <svg ref={drag.svg} viewBox={`0 0 ${W} ${H}`} className={frame} role="group" aria-label="Easing curve" {...drag.handlers}>
      <rect x={left} y={py(1)} width={side} height={side} fill="none" stroke="var(--line)" />
      <path d={`M${px(0)} ${py(0)}C${px(x1)} ${py(y1)} ${px(x2)} ${py(y2)} ${px(1)} ${py(1)}`} fill="none" stroke="var(--accent)" strokeWidth={2} />
      {[[x1, y1, 0, 0], [x2, y2, 1, 1]].map(([x, y, fx, fy], i) => (
        <g key={i}>
          <line x1={px(fx)} y1={py(fy)} x2={px(x)} y2={py(y)} stroke="var(--dim)" />
          <circle cx={px(x)} cy={clamp(py(y), 6, H - 6)} r={5} fill="var(--panel)" stroke="var(--accent)" strokeWidth={2} tabIndex={0} role="button" aria-label={`Curve handle ${i + 1}`}
            className="cursor-grab outline-none focus-visible:fill-accent" onPointerDown={drag.start(i)}
            onKeyDown={(e) => {
              const d = { ArrowLeft: [-0.02, 0], ArrowRight: [0.02, 0], ArrowUp: [0, 0.02], ArrowDown: [0, -0.02] }[e.key]
              if (!d) return
              e.preventDefault()
              move(i, x + d[0], y + d[1])
            }} />
        </g>
      ))}
    </svg>
  )
}
