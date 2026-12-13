import { AlignCenter, AlignLeft, AlignRight, Diamond, RotateCcw, X } from 'lucide-react'
import { memo, useState, type ReactNode } from 'react'
import { Button, cn, IconButton, NumberInput, Select, Slider } from '@/components/ui'
import { effectAmount, effectName, EFFECTS, LOOKS, RAMPS, TRANSITIONS } from '@/model/catalog'
import { endOf, findClip, fpsLabel, propAt, speedOf, timecode, toRational } from '@/model/time'
import { defaults, type Clip, type MaskShape, type NumericProp, type TextStyle, type TrackKind } from '@/model/types'
import { KeyframeEditor, RampEditor } from '@/panels/Curves'
import { Mixer } from '@/panels/Mixer'
import { applyLook, applyTransition, freezeAtPlayhead, onSound, toggleEffect } from '@/state/commands'
import { useEditor } from '@/state/editor'
import { transport, useTransport } from '@/state/transport'
import { openDialog, useUi } from '@/state/ui'

const TABS = ['Video', 'Audio', 'Animation', 'Speed', 'Adjustment', 'Mask', 'Effects'] as const
type Tab = (typeof TABS)[number]

const AVAILABLE: Record<TrackKind, Tab[]> = {
  video: [...TABS],
  audio: ['Audio', 'Speed'],
  text: ['Video', 'Animation'],
  caption: ['Video', 'Animation'],
  adjustment: ['Adjustment', 'Effects'],
}

export function Inspector() {
  const project = useEditor((s) => s.project)
  const id = useEditor((s) => s.selection[0])
  const count = useEditor((s) => s.selection.length)
  const [wanted, setWanted] = useState<Tab>('Video')
  const found = id ? findClip(project, id) : undefined
  if (!found) return <ProjectSummary />
  const { clip, track } = found
  const tabs = AVAILABLE[track.kind]
  const tab = tabs.includes(wanted) ? wanted : tabs[0]
  return (
    <section aria-label="Inspector" className="flex h-full min-h-0 flex-col bg-panel">
      <div className="flex h-10 shrink-0 items-center gap-2 border-b border-line px-3">
        <span className="min-w-0 flex-1 truncate font-medium">{clip.text?.content.split('\n')[0] || clip.name || clip.id}</span>
        <span className="shrink-0 text-[11px] text-dim">{count > 1 ? `1 of ${count} selected` : track.name || track.kind}</span>
      </div>
      <div role="tablist" aria-label="Clip properties" className="flex shrink-0 flex-wrap gap-x-0.5 border-b border-line px-1.5">
        {tabs.map((t) => (
          <button key={t} type="button" role="tab" aria-selected={t === tab} onClick={() => setWanted(t)}
            className={cn('h-7 border-b-2 border-transparent px-1.5 text-dim hover:text-text', t === tab && 'border-accent text-text')}>{t}</button>
        ))}
      </div>
      <div role="tabpanel" className="min-h-0 flex-1 overflow-y-auto pb-4" key={clip.id}>
        {track.locked && <p className="border-b border-line px-3 py-2 text-[11px] text-dim">This track is locked.</p>}
        <fieldset disabled={track.locked} className={cn('min-w-0', track.locked && 'pointer-events-none opacity-50')}>
          <Panel tab={tab} clip={clip} />
        </fieldset>
      </div>
    </section>
  )
}

function Panel({ tab, clip }: { tab: Tab; clip: Clip }) {
  switch (tab) {
    case 'Video':
      return (
        <>
          {clip.text && <TextSection clip={clip} text={clip.text} />}
          <Section title="Transform" clip={clip} reset={['x', 'y', 'scale', 'rotation', 'opacity', 'anchorX', 'anchorY']}>
            <Row clip={clip} prop="x" label="Position X" min={-100} max={100} unit="%" />
            <Row clip={clip} prop="y" label="Position Y" min={-100} max={100} unit="%" />
            <Row clip={clip} prop="scale" label="Scale" min={1} max={400} unit="%" />
            <Row clip={clip} prop="rotation" label="Rotation" min={-180} max={180} unit="°" />
            <Row clip={clip} prop="opacity" label="Opacity" min={0} max={100} unit="%" />
            <Row clip={clip} prop="anchorX" label="Anchor X" min={0} max={100} unit="%" />
            <Row clip={clip} prop="anchorY" label="Anchor Y" min={0} max={100} unit="%" />
          </Section>
          {!clip.text && (
            <Section title="Crop" clip={clip} reset={['cropL', 'cropT', 'cropR', 'cropB']}>
              <Row clip={clip} prop="cropL" label="Left" min={0} max={90} unit="%" />
              <Row clip={clip} prop="cropT" label="Top" min={0} max={90} unit="%" />
              <Row clip={clip} prop="cropR" label="Right" min={0} max={90} unit="%" />
              <Row clip={clip} prop="cropB" label="Bottom" min={0} max={90} unit="%" />
            </Section>
          )}
        </>
      )
    case 'Audio':
      return <AudioSection clip={clip} />
    case 'Animation':
      return <AnimationSection clip={clip} />
    case 'Speed':
      return <SpeedSection clip={clip} />
    case 'Adjustment':
      return (
        <Section title="Color" clip={clip} reset={[...COLORS]}>
          {COLORS.map((p) => (
            <Row key={p} clip={clip} prop={p} label={p[0].toUpperCase() + p.slice(1)} min={p === 'hue' ? -180 : -100} max={p === 'hue' ? 180 : 100} unit={p === 'hue' ? '°' : undefined} />
          ))}
        </Section>
      )
    case 'Mask':
      return (
        <Section title="Mask" clip={clip} reset={['maskSize', 'maskFeather']}>
          <Line label="Shape">
            <Select label="Mask shape" className="flex-1" value={clip.props?.mask ?? 'none'} onChange={(mask) => patch(clip, { mask: mask as MaskShape }, 'Change mask')}
              options={[{ value: 'none', label: 'None' }, { value: 'ellipse', label: 'Ellipse' }, { value: 'rectangle', label: 'Rectangle' }, { value: 'split', label: 'Split' }]} />
          </Line>
          {(clip.props?.mask ?? 'none') !== 'none' && (
            <>
              <Row clip={clip} prop="maskSize" label="Size" min={1} max={100} unit="%" />
              <Row clip={clip} prop="maskFeather" label="Feather" min={0} max={100} unit="%" />
            </>
          )}
        </Section>
      )
    case 'Effects':
      return <EffectsSection clip={clip} />
  }
}

/** In the order people usually grade: light first, then colour. */
const COLORS = ['exposure', 'brightness', 'contrast', 'highlights', 'shadows', 'whites', 'blacks', 'saturation', 'temperature', 'tint', 'hue'] as const

const update = (clip: Clip, change: Record<string, unknown>, label: string, merge?: string) =>
  void useEditor.getState().run([{ op: 'clip.update', params: { clipId: clip.id, ...change } }], label, merge)
const patch = (clip: Clip, props: Clip['props'], label: string, merge?: string) => update(clip, { props }, label, merge)

function Section({ title, children, clip, reset }: { title: string; children: ReactNode; clip?: Clip; reset?: NumericProp[] }) {
  const changed = clip && reset?.some((p) => clip.keys?.[p] || (clip.props?.[p] ?? defaults[p]) !== defaults[p])
  return (
    <div className="border-b border-line px-3 py-2">
      <div className="flex h-7 items-center justify-between">
        <h3 className="font-medium">{title}</h3>
        {changed && (
          <IconButton size="small" label={`Reset ${title.toLowerCase()}`}
            onClick={() => update(clip, {
              props: Object.fromEntries(reset!.map((p) => [p, defaults[p]])),
              keys: Object.fromEntries(Object.entries(clip.keys ?? {}).filter(([k]) => !reset!.includes(k as NumericProp))),
            }, `Reset ${title.toLowerCase()}`)}><RotateCcw /></IconButton>
        )}
      </div>
      {children}
    </div>
  )
}

const Line = ({ label, children }: { label: string; children: ReactNode }) => (
  <div className="flex h-8 items-center gap-2"><span className="w-[70px] shrink-0 truncate text-dim">{label}</span>{children}</div>
)

/** One animatable property: slider, number and keyframe toggle. */
const Row = memo(({ clip, prop, label, min, max, unit }: { clip: Clip; prop: NumericProp; label: string; min: number; max: number; unit?: string }) => {
  const keys = clip.keys?.[prop]
  const local = (us: number) => Math.min(clip.durationUs, Math.max(0, us - clip.startUs))
  const value = useTransport((us) => (keys ? propAt(clip, prop, local(us)) : propAt(clip, prop, 0)))
  const near = (at: number, us: number) => Math.abs(at - us) < 20_000
  const onKey = useTransport((us) => !!keys?.some((k) => near(k.atUs, local(us))))
  const write = (v: number) => {
    if (!keys) return patch(clip, { [prop]: v }, label, `${clip.id}-${prop}`)
    // An animated property records the change at the playhead.
    const at = local(transport.timeUs)
    const next = [...keys.filter((k) => !near(k.atUs, at)), { ...keys.find((k) => near(k.atUs, at)), atUs: at, value: v }].sort((a, b) => a.atUs - b.atUs)
    update(clip, { keys: { ...clip.keys, [prop]: next } }, label, `${clip.id}-${prop}-${at}`)
  }
  const toggleKey = () => {
    const at = local(transport.timeUs)
    const next = onKey ? keys!.filter((k) => !near(k.atUs, at)) : [...(keys ?? []), { atUs: at, value }].sort((a, b) => a.atUs - b.atUs)
    const { [prop]: _, ...rest } = clip.keys ?? {}
    // Removing the last keyframe keeps the value it had.
    update(clip, next.length ? { keys: { ...rest, [prop]: next } } : { keys: rest, props: { [prop]: value } }, onKey ? 'Remove keyframe' : 'Add keyframe')
  }
  return (
    <Line label={label}>
      <Slider label={label} value={value} min={min} max={max} onChange={write} />
      <NumberInput label={`${label} value`} value={value} min={min} max={max} unit={unit} onChange={write} />
      <IconButton size="small" className={cn('-mx-1 w-5', onKey ? 'text-warn' : keys && 'text-warn/60')} label={onKey ? `Remove ${label} keyframe` : `Add ${label} keyframe at playhead`} onClick={toggleKey}>
        <Diamond className={cn('size-3', onKey && 'fill-current')} />
      </IconButton>
    </Line>
  )
})

function TextSection({ clip, text }: { clip: Clip; text: TextStyle }) {
  const set = (change: Partial<TextStyle>, label = 'Edit text') => update(clip, { text: { ...text, ...change } }, label, `${clip.id}-${Object.keys(change)[0]}`)
  return (
    <Section title="Text">
      <textarea aria-label="Text content" rows={3} value={text.content} onChange={(e) => set({ content: e.target.value })}
        className="mb-1 w-full resize-y rounded border border-line bg-bg p-2 outline-none focus:border-accent" />
      <Line label="Size">
        <Slider label="Text size" value={text.size} min={1} max={40} step={0.5} onChange={(size) => set({ size })} />
        <NumberInput label="Text size value" value={text.size} min={1} max={40} unit="%" onChange={(size) => set({ size })} />
      </Line>
      <Line label="Spacing">
        <Slider label="Letter spacing" value={text.letterSpacing} min={0} max={1} step={0.01} onChange={(letterSpacing) => set({ letterSpacing })} />
        <NumberInput label="Letter spacing value" value={text.letterSpacing} min={0} max={1} unit="em" onChange={(letterSpacing) => set({ letterSpacing })} />
      </Line>
      <Line label="Weight">
        <Select label="Text weight" className="flex-1" value={String(text.weight)} onChange={(v) => set({ weight: Number(v) })}
          options={[['300', 'Light'], ['400', 'Regular'], ['500', 'Medium'], ['600', 'Semibold'], ['700', 'Bold']].map(([value, label]) => ({ value, label }))} />
        <input type="color" aria-label="Text color" value={text.color} onChange={(e) => set({ color: e.target.value })} className="h-7 w-9 rounded border border-line bg-raised p-0.5" />
      </Line>
      <Line label="Alignment">
        {([['left', AlignLeft], ['center', AlignCenter], ['right', AlignRight]] as const).map(([align, Icon]) => (
          <IconButton key={align} label={`Align ${align}`} active={text.align === align} onClick={() => set({ align })}><Icon /></IconButton>
        ))}
        <Button className="ml-auto" active={text.background} aria-pressed={text.background} onClick={() => set({ background: !text.background })}>Background</Button>
      </Line>
    </Section>
  )
}

function AudioSection({ clip }: { clip: Clip }) {
  const asset = useEditor((s) => s.project.assets.find((a) => a.id === clip.assetId))
  if (asset && !asset.hasAudio) return <p className="p-3 text-dim">This clip has no audio.</p>
  const seconds = (prop: 'fadeInUs' | 'fadeOutUs', label: string) => {
    const value = (clip.props?.[prop] ?? 0) / 1e6
    const max = clip.durationUs / 2e6
    const write = (v: number) => patch(clip, { [prop]: Math.round(v * 1e6) }, label, `${clip.id}-${prop}`)
    return (
      <Line label={label}>
        <Slider label={label} value={value} min={0} max={max} step={0.05} onChange={write} />
        <NumberInput label={`${label} value`} value={value} min={0} max={max} unit="s" onChange={write} />
      </Line>
    )
  }
  return (
    <Section title="Volume" clip={clip} reset={['volume', 'fadeInUs', 'fadeOutUs']}>
      <Row clip={clip} prop="volume" label="Volume" min={0} max={200} unit="%" />
      {seconds('fadeInUs', 'Fade in')}
      {seconds('fadeOutUs', 'Fade out')}
      <div className="grid grid-cols-2 gap-1.5 pt-2">
        <Button variant="outline" onClick={() => onSound('clip.normalize', 'Normalise loudness')}>Normalise</Button>
        <Button variant="outline" onClick={() => onSound('marker.beats', 'Mark beats')}>Mark beats</Button>
        <Button variant="outline" onClick={() => onSound('clip.detach', 'Extract audio')} disabled={asset?.kind !== 'video'}>Extract audio</Button>
      </div>
      <p className="pt-1.5 text-[11px] text-dim">Normalise brings the clip to -16 LUFS without clipping. Equaliser, compression and ducking are in the audio mixer.</p>
    </Section>
  )
}

function AnimationSection({ clip }: { clip: Clip }) {
  return (
    <>
      {clip.text && (
        <Section title="Text animation">
          <Select label="Text animation" className="w-full" value={clip.text.animation} onChange={(animation) => update(clip, { text: { ...clip.text, animation } }, 'Change text animation')}
            options={[['none', 'None'], ['fade', 'Fade'], ['rise', 'Rise'], ['typewriter', 'Typewriter'], ['tracking', 'Tracking']].map(([value, label]) => ({ value, label }))} />
        </Section>
      )}
      <Section title="Camera moves">
        <div className="grid grid-cols-2 gap-1.5">{LOOKS.filter((l) => !l.effects && !l.props && l.group !== 'Flash').map((l) => <Button key={l.id} variant="outline" onClick={() => applyLook(l)}>{l.name}</Button>)}</div>
      </Section>
      <Section title="Keyframes">
        <KeyframeEditor key={clip.id} clip={clip} update={(keys, label, merge) => update(clip, { keys }, label, merge)} />
      </Section>
    </>
  )
}

function SpeedSection({ clip }: { clip: Clip }) {
  const run = useEditor((s) => s.run)
  const asset = useEditor((s) => s.project.assets.find((a) => a.id === clip.assetId))
  if (asset?.kind === 'image') return <p className="p-3 text-dim">Still images have no speed.</p>
  if (clip.freeze) return <p className="p-3 text-dim">This clip holds one frame, so it has no speed. Drag its edges to change how long it lasts.</p>
  const speed = speedOf(clip)
  const ramp = RAMPS.find((r) => JSON.stringify(r.points) === JSON.stringify(clip.ramp))
  const setRamp = (params: Record<string, unknown>, label: string, merge?: string) => void run([{ op: 'clip.ramp', params: { clipId: clip.id, ...params } }], label, merge)
  const apply = (v: number) => void run([{ op: 'clip.speed', params: { clipId: clip.id, speed: toRational(v), ripple: true } }], `Set speed to ${v}x`)
  return (
    <>
    <Section title="Speed">
      <Line label="Speed">
        <NumberInput label="Speed" className="flex-1" value={speed} min={0.1} max={16} unit="x" onChange={apply} />
      </Line>
      <div className="grid grid-cols-5 gap-1 py-1">{[0.25, 0.5, 1, 2, 4].map((v) => <Button key={v} variant="outline" className="px-0" active={speed === v} onClick={() => apply(v)}>{v}x</Button>)}</div>
      <p className="pt-1 text-[11px] text-dim">The same footage plays faster or slower, and later clips on the track move to follow.</p>
    </Section>
    <Section title="Speed ramp">
      <Select label="Speed ramp" className="w-full" value={ramp?.id ?? (clip.ramp ? 'custom' : 'none')} onChange={(preset) => preset !== 'custom' && setRamp({ preset }, 'Change speed ramp')}
        options={[{ value: 'none', label: 'None' }, ...RAMPS.map((r) => ({ value: r.id, label: r.name })), { value: 'custom', label: 'Custom', disabled: !clip.ramp }]} />
      {clip.ramp && (
        <div className="pt-1.5">
          <RampEditor points={clip.ramp} onChange={(points) => setRamp({ points }, 'Change speed ramp', `${clip.id}-ramp`)} />
          <p className="pt-1 text-[11px] text-dim">Drag points up to go faster and down to slow down. Double-click adds or removes a point. The clip keeps its length, and sound follows the speed like tape.</p>
        </div>
      )}
    </Section>
    <Section title="Direction and stills">
      <div className="grid grid-cols-2 gap-1.5 py-1">
        <Button variant="outline" active={!!clip.reverse} aria-pressed={!!clip.reverse} onClick={() => void run([{ op: 'clip.reverse', params: { clipId: clip.id, forward: !!clip.reverse } }], clip.reverse ? 'Play forwards' : 'Reverse clip')}>Reverse</Button>
        {asset?.kind === 'video' && <Button variant="outline" onClick={() => void freezeAtPlayhead()}>Freeze frame</Button>}
      </div>
      {asset?.kind === 'video' && <p className="text-[11px] text-dim">Freeze holds the frame under the playhead for 2 seconds and moves later clips to make room.</p>}
    </Section>
    </>
  )
}

function EffectsSection({ clip }: { clip: Clip }) {
  const { transition, effects = [] } = clip
  return (
    <>
      {clip.assetId && (
        <Section title="Transition in">
          <Select label="Transition" className="w-full" value={transition?.type ?? 'none'} onChange={(v) => void applyTransition(v === 'none' ? undefined : v, clip.id)}
            options={[{ value: 'none', label: 'None' }, ...TRANSITIONS.map((t) => ({ value: t.id, label: t.name }))]} />
          {transition && (
            <Line label="Duration">
              <Slider label="Transition duration" value={transition.durationUs / 1e6} min={0.1} max={3} step={0.05}
                onChange={(v) => update(clip, { transition: { ...transition, durationUs: Math.round(v * 1e6) } }, 'Change transition', `${clip.id}-transition`)} />
              <NumberInput label="Transition duration value" value={transition.durationUs / 1e6} min={0.1} max={3} unit="s"
                onChange={(v) => update(clip, { transition: { ...transition, durationUs: Math.round(v * 1e6) } }, 'Change transition')} />
            </Line>
          )}
        </Section>
      )}
      <Section title="Effects">
        {effects.map((e) => (
          <div key={e} className="border-b border-line/60 py-1"><div className="flex h-7 items-center justify-between"><span>{effectName(e)}</span><IconButton size="small" label={`Remove ${effectName(e)}`} onClick={() => void toggleEffect(e, effectName(e))}><X /></IconButton></div>{effectAmount(e) && <Row clip={clip} prop={effectAmount(e)!} label="Strength" min={0} max={300} unit="%" />}</div>
        ))}
        <Select label="Add effect" className="mt-1 w-full" value="add" onChange={(v) => void toggleEffect(v, effectName(v))}
          options={[{ value: 'add', label: 'Add effect', disabled: true }, ...EFFECTS.filter((e) => !effects.includes(e.id)).map((e) => ({ value: e.id, label: e.name }))]} />
      </Section>
    </>
  )
}

function ProjectSummary() {
  const { settings, tracks, assets, name } = useEditor((s) => s.project)
  const source = useEditor((s) => s.source)
  const mixer = useUi((s) => s.mixerOpen)
  const end = Math.max(0, ...tracks.flatMap((t) => t.clips.map(endOf)))
  const rows = [
    ['Name', name], ['Stored in', source.kind === 'core' ? source.file : 'This browser (demo)'], ['Resolution', `${settings.width}×${settings.height}`],
    ['Frame rate', `${fpsLabel(settings.fps)} fps`], ['Duration', timecode(settings, end)], ['Tracks', tracks.length], ['Clips', tracks.reduce((n, t) => n + t.clips.length, 0)], ['Media', assets.length],
  ]
  return (
    <section aria-label="Inspector" className="flex h-full min-h-0 flex-col bg-panel">
      <div role="tablist" aria-label="Project" className="flex h-10 shrink-0 items-end border-b border-line px-1.5">
        {(['Project', 'Audio mixer'] as const).map((t) => (
          <button key={t} type="button" role="tab" aria-selected={mixer === (t === 'Audio mixer')} onClick={() => useUi.setState({ mixerOpen: t === 'Audio mixer' })}
            className={cn('h-9 border-b-2 border-transparent px-2 text-dim hover:text-text', mixer === (t === 'Audio mixer') && 'border-accent text-text')}>{t}</button>
        ))}
      </div>
      {mixer ? <div className="min-h-0 flex-1 overflow-y-auto"><Mixer /></div> : <>
      <dl className="px-3 py-2">{rows.map(([k, v]) => <div key={k} className="flex h-7 items-center justify-between gap-3"><dt className="text-dim">{k}</dt><dd className="truncate">{v}</dd></div>)}</dl>
      <div className="px-3"><Button variant="outline" className="w-full" onClick={() => openDialog('project-settings')}>Project settings</Button></div>
      <p className="p-3 text-dim">Select a clip on the timeline to edit its properties.</p>
      </>}
    </section>
  )
}
