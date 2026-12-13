import { useEffect, useRef } from 'react'
import { NumberInput, Select, Slider } from '@/components/ui'
import type { Track, TrackAudio } from '@/model/types'
import { peak } from '@/preview/audio'
import { useEditor } from '@/state/editor'
import { usePlaying } from '@/state/transport'

const FLOOR = -48

/** A peak meter from -48 to 0 dBFS. It is still while nothing plays. */
export function Meter({ track, label }: { track?: string; label: string }) {
  const bar = useRef<HTMLDivElement>(null)
  const playing = usePlaying()
  useEffect(() => {
    if (!playing) {
      bar.current!.style.transform = 'scaleX(0)'
      return
    }
    let frame = 0
    let shown = 0
    const tick = () => {
      const db = 20 * Math.log10(peak(track) + 1e-6)
      shown = Math.max(Math.min(1, Math.max(0, 1 - db / FLOOR)), shown - 0.015)
      const el = bar.current!
      el.style.transform = `scaleX(${shown})`
      el.style.background = db > -1 ? 'var(--danger)' : 'var(--teal)'
      frame = requestAnimationFrame(tick)
    }
    tick()
    return () => cancelAnimationFrame(frame)
  }, [playing, track])
  return <div role="img" aria-label={label} className="h-1.5 overflow-hidden rounded-sm bg-raised"><div ref={bar} className="h-full origin-left" style={{ transform: 'scaleX(0)' }} /></div>
}

const BANDS = [['gainDb', 'Volume'], ['lowDb', 'Bass'], ['midDb', 'Middle'], ['highDb', 'Treble']] as const

function Strip({ track, others }: { track: Track; others: Track[] }) {
  const audio = track.audio ?? {}
  const set = (change: Partial<TrackAudio>, label: string) =>
    void useEditor.getState().run([{ op: 'track.audio', params: { trackId: track.id, ...change } }], label, `${track.id}-${Object.keys(change)[0]}`)
  const row = (key: keyof Omit<TrackAudio, 'duckUnder'>, label: string, min: number, max: number, unit: string) => (
    <div key={key} className="flex h-7 items-center gap-2">
      <span className="w-[70px] shrink-0 text-dim">{label}</span>
      <Slider label={`${track.name} ${label}`} value={audio[key] ?? 0} min={min} max={max} step={0.5} onChange={(v) => set({ [key]: v }, `${label} of ${track.name}`)} />
      <NumberInput label={`${track.name} ${label} value`} value={audio[key] ?? 0} min={min} max={max} unit={unit} onChange={(v) => set({ [key]: v }, `${label} of ${track.name}`)} />
    </div>
  )
  return (
    <div className="border-b border-line px-3 py-2">
      <div className="flex items-center justify-between pb-1.5"><h3 className="truncate font-medium">{track.name || track.kind}</h3>{track.muted && <span className="text-[11px] text-dim">Muted</span>}</div>
      <Meter track={track.id} label={`Level of ${track.name}`} />
      <div className="pt-1">
        {BANDS.map(([key, label]) => row(key, label, -24, 24, 'dB'))}
        {row('compress', 'Compress', 0, 100, '%')}
        <div className="flex h-7 items-center gap-2">
          <span className="w-[70px] shrink-0 text-dim">Duck under</span>
          <Select label={`Duck ${track.name} under`} className="min-w-0 flex-1" value={audio.duckUnder || 'none'} onChange={(v) => set({ duckUnder: v === 'none' ? '' : v }, 'Change ducking')}
            options={[{ value: 'none', label: 'Nothing' }, ...others.map((t) => ({ value: t.id, label: t.name || t.kind }))]} />
        </div>
        {audio.duckUnder && row('duckDb', 'Lower by', 0, 60, 'dB')}
      </div>
    </div>
  )
}

export function Mixer() {
  const tracks = useEditor((s) => s.project.tracks)
  const sounding = tracks.filter((t) => t.kind === 'audio' || t.kind === 'video')
  return (
    <>
      <div className="border-b border-line px-3 py-2"><h3 className="pb-1.5 font-medium">Whole mix</h3><Meter label="Level of the whole mix" /></div>
      {sounding.map((t) => <Strip key={t.id} track={t} others={sounding.filter((o) => o !== t)} />)}
      {!sounding.length && <p className="p-3 text-dim">Add a video or audio track to mix it here.</p>}
    </>
  )
}
