import { Clapperboard, FilePlus2, FolderOpen, LayoutTemplate, TriangleAlert } from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import { api, fileName, type ProjectFile, type Provider, type RenderJob } from '@/backend/api'
import { Button, cn, Field, Modal, Note, NumberInput, Select, Switch, TextInput } from '@/components/ui'
import { emptyProject, TEMPLATES } from '@/dev/demo'
import { fpsLabel, projectEnd, timecode } from '@/model/time'
import type { Rational, Settings } from '@/model/types'
import { HardwareTable } from '@/panels/Hardware'
import { ProviderForm } from '@/panels/Assistant'
import { errorText, useEditor } from '@/state/editor'
import { customize, openDialog, performanceOf, PROFILES, useUi, type DialogName, type Profile } from '@/state/ui'
import { transport } from '@/state/transport'
import { SHORTCUTS } from '@/state/shortcuts'
import { useTemplate } from './templates'

const close = () => useUi.setState({ dialog: undefined })

export default function Dialogs({ name }: { name: DialogName }) {
  switch (name) {
    case 'welcome': return <Welcome />
    case 'new-project': return <NewProject />
    case 'save': return <SaveProject />
    case 'project-settings': return <ProjectSettings />
    case 'export': return <Export />
    case 'queue': return <Queue />
    case 'performance': return <Performance />
    case 'ai-providers': return <Providers />
    case 'mcp': return <Mcp />
    case 'shortcuts': return <Shortcuts />
    case 'templates': return <Templates />
    case 'preferences': return <Preferences />
    case 'about': return <About />
  }
}

const SIZES = [['1920x1080', '1080p, 16:9'], ['3840x2160', '4K, 16:9'], ['2560x1440', '1440p, 16:9'], ['1280x720', '720p, 16:9'], ['1080x1920', 'Vertical, 9:16'], ['1080x1080', 'Square, 1:1'], ['1080x1350', 'Portrait, 4:5']]
const RATES: Rational[] = [{ num: 24000, den: 1001 }, { num: 24, den: 1 }, { num: 25, den: 1 }, { num: 30000, den: 1001 }, { num: 30, den: 1 }, { num: 50, den: 1 }, { num: 60, den: 1 }]
const rateKey = (r: Rational) => `${r.num}/${r.den}`

function FormatFields({ value, onChange }: { value: Settings; onChange: (s: Settings) => void }) {
  const size = `${value.width}x${value.height}`
  const sizes = SIZES.some(([v]) => v === size) ? SIZES : [...SIZES, [size, `${value.width}×${value.height}`]]
  const rates = RATES.some((r) => rateKey(r) === rateKey(value.fps)) ? RATES : [...RATES, value.fps]
  return (
    <>
      <Field label="Resolution">
        <Select label="Resolution" className="w-44" value={size} options={sizes.map(([v, label]) => ({ value: v, label }))}
          onChange={(v) => { const [width, height] = v.split('x').map(Number); onChange({ ...value, width, height }) }} />
      </Field>
      <Field label="Frame rate">
        <Select label="Frame rate" className="w-44" value={rateKey(value.fps)} options={rates.map((r) => ({ value: rateKey(r), label: `${fpsLabel(r)} fps` }))}
          onChange={(v) => { const [num, den] = v.split('/').map(Number); onChange({ ...value, fps: { num, den } }) }} />
      </Field>
    </>
  )
}

function RecentProjects() {
  const core = useEditor((s) => s.core)
  const [items, setItems] = useState<ProjectFile[]>()
  const [error, setError] = useState('')
  useEffect(() => {
    if (core === 'online') api.projects().then(setItems, (e) => setError(errorText(e)))
  }, [core])
  const open = async (file: string) => {
    try {
      await useEditor.getState().openCore(file)
      close()
    } catch (e) {
      setError(errorText(e))
    }
  }
  const restore = async (file: string) => {
    try {
      const r = await api.recover(file)
      await useEditor.getState().openCore(file)
      close()
      useEditor.getState().notify(`Restored ${file} to revision ${r.revision}.${r.kept ? ` The damaged file is kept as ${r.kept.split(/[\\/]/).pop()}.` : ''}`)
    } catch (e) {
      setError(errorText(e))
    }
  }
  if (core !== 'online') return <Note>Saved projects appear here when the PKV core is running. The demo project works without it.</Note>
  if (error) return <Note tone="warn">{error}</Note>
  if (!items) return <p className="text-dim">Loading projects</p>
  if (!items.length) return <p className="text-dim">No saved projects yet. Create one to get started.</p>
  return (
    <ul className="max-h-64 overflow-y-auto">
      {items.map((p) => (
        <li key={p.file}>
          {p.damaged ? (
            <div className="flex items-center gap-3 border-b border-line px-1 py-2">
              <TriangleAlert className="size-4 shrink-0 text-warn" />
              <span className="min-w-0 flex-1"><span className="block truncate">{p.name}</span><span className="block truncate text-[11px] text-dim">This file is damaged. Restore it from its last good save; the damaged file is kept.</span></span>
              <Button variant="outline" onClick={() => void restore(p.file)}>Restore</Button>
            </div>
          ) : (
          <button type="button" onClick={() => void open(p.file)} className="flex w-full items-center gap-3 border-b border-line px-1 py-2 text-left hover:bg-raised">
            <FolderOpen className="size-4 text-accent" />
            <span className="min-w-0 flex-1"><span className="block truncate">{p.name}</span><span className="block truncate text-[11px] text-dim">{p.file}</span></span>
            <span className="text-[11px] text-dim">{p.settings.width}×{p.settings.height}<br />{new Date(p.modified).toLocaleDateString()}</span>
          </button>
          )}
        </li>
      ))}
    </ul>
  )
}

function Welcome() {
  const onStart = useUi((s) => s.welcomeOnStart)
  return (
    <Modal wide title="Welcome to PKV AI Studio" onClose={close}
      footer={<label className="mr-auto flex items-center gap-2 text-dim"><Switch label="Show at startup" checked={onStart} onChange={(v) => useUi.setState({ welcomeOnStart: v })} />Show at startup</label>}>
      <div className="grid gap-6 sm:grid-cols-[200px_1fr]">
        <div className="flex flex-col gap-2">
          <Button variant="solid" className="h-9 justify-start px-3" onClick={() => openDialog('new-project')}><FilePlus2 />New project</Button>
          <Button variant="outline" className="h-9 justify-start px-3" onClick={() => openDialog('templates')}><LayoutTemplate />Start from a template</Button>
          <Button variant="outline" className="h-9 justify-start px-3" onClick={close}><Clapperboard />Continue editing</Button>
        </div>
        <div><h3 className="pb-2 font-medium">Recent projects</h3><RecentProjects /></div>
      </div>
    </Modal>
  )
}

function SaveProject() {
  const project = useEditor((s) => s.project)
  const [name, setName] = useState(project.name)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const save = async () => {
    setBusy(true)
    setError('')
    try {
      await useEditor.getState().saveToCore(fileName(name), name.trim())
      close()
      useEditor.getState().notify(`Saved ${fileName(name)}. Further edits are saved automatically.`)
    } catch (e) {
      setError(errorText(e))
      setBusy(false)
    }
  }
  return (
    <Modal title="Save as project file" onClose={close} footer={<><Button onClick={close}>Cancel</Button><Button variant="solid" disabled={busy || !name.trim()} onClick={() => void save()}>{busy ? 'Saving' : 'Save project'}</Button></>}>
      <Field label="Name" hint={`Creates ${fileName(name)} in the workspace`}><TextInput aria-label="Project name" autoFocus className="w-64" maxLength={100} value={name} onChange={(e) => setName(e.target.value)} /></Field>
      <p className="pt-2 text-dim">Copies the timeline and its {project.assets.length} media files. The command line and MCP clients can then edit the same project.</p>
      {error && <p className="pt-2 text-danger">{error}</p>}
    </Modal>
  )
}

function NewProject() {
  const core = useEditor((s) => s.core === 'online')
  const [name, setName] = useState('Untitled project')
  const [saved, setSaved] = useState(true)
  const [settings, setSettings] = useState<Settings>({ width: 1920, height: 1080, fps: { num: 30, den: 1 }, sampleRate: 48000 })
  const [error, setError] = useState('')
  const file = fileName(name)
  const create = async () => {
    const { open, openCore } = useEditor.getState()
    try {
      if (saved && core) {
        await api.create(file, name.trim(), settings)
        await openCore(file)
        await useEditor.getState().run([
          { op: 'track.add', params: { kind: 'video', name: 'Video 1' } },
          { op: 'track.add', params: { kind: 'audio', name: 'Audio 1' } },
        ], 'Add starting tracks')
      } else open(emptyProject(name.trim(), settings), { kind: 'demo' })
      close()
    } catch (e) {
      setError(errorText(e))
    }
  }
  return (
    <Modal title="New project" onClose={close} footer={<><Button onClick={close}>Cancel</Button><Button variant="solid" disabled={!name.trim()} onClick={() => void create()}>Create project</Button></>}>
      <Field label="Name"><TextInput aria-label="Project name" autoFocus className="w-64" maxLength={100} value={name} onChange={(e) => setName(e.target.value)} /></Field>
      <FormatFields value={settings} onChange={setSettings} />
      <Field label="Save to disk with the PKV core" hint={core ? `Creates ${file} in the workspace` : 'The PKV core is not running'}>
        <Switch label="Save to disk with the PKV core" checked={saved && core} disabled={!core} onChange={setSaved} />
      </Field>
      <div className="pt-2">
        {!(saved && core) && <Note>This project will stay in this browser. Use File, Save as project file to keep it on disk.</Note>}
      </div>
      {error && <p className="pt-2 text-danger">{error}</p>}
    </Modal>
  )
}

function ProjectSettings() {
  const { project, run } = useEditor.getState()
  const [settings, setSettings] = useState(project.settings)
  return (
    <Modal title="Project settings" onClose={close} footer={<><Button onClick={close}>Cancel</Button><Button variant="solid" onClick={() => void run([{ op: 'settings.update', params: { ...settings } }], 'Change project settings').then((ok) => ok && close())}>Apply</Button></>}>
      <Field label="Name"><span className="text-dim">{project.name}</span></Field>
      <FormatFields value={settings} onChange={setSettings} />
      <Field label="Audio sample rate">
        <Select label="Audio sample rate" className="w-44" value={String(settings.sampleRate)} onChange={(v) => setSettings({ ...settings, sampleRate: Number(v) })}
          options={[44100, 48000, 96000].map((r) => ({ value: String(r), label: `${r / 1000} kHz` }))} />
      </Field>
    </Modal>
  )
}

const options = (list: string[][]) => list.map(([value, label]) => ({ value, label }))
const CODECS = options([['h264', 'H.264, plays everywhere'], ['hevc', 'H.265, smaller files']])
const QUALITIES = options([['draft', 'Draft'], ['standard', 'Standard'], ['high', 'High'], ['custom', 'Custom bitrate']])
const HARDWARE = [['qsv', 'Intel Quick Sync'], ['nvenc', 'NVIDIA NVENC'], ['amf', 'AMD AMF']]

function Export() {
  const project = useEditor((s) => s.project)
  const source = useEditor((s) => s.source)
  const hardware = useEditor((s) => s.hardware)
  const ready = useEditor((s) => s.core === 'online' && s.engine)
  const [name, setName] = useState(project.name)
  const [format, setFormat] = useState('mp4')
  const [codec, setCodec] = useState('h264')
  const [encoder, setEncoder] = useState('auto')
  const [quality, setQuality] = useState('standard')
  const [bitrate, setBitrate] = useState(12)
  const [size, setSize] = useState('project')
  const [rate, setRate] = useState('project')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [frameFailed, setFrameFailed] = useState(false)
  const [at] = useState(() => Math.min(transport.timeUs, Math.max(0, projectEnd(project) - 1)))
  const { width, height } = project.settings
  const short = size === 'project' ? Math.min(width, height) : Number(size)
  const even = (v: number) => Math.round((v * short) / Math.min(width, height) / 2) * 2
  const encoders = [
    ['auto', 'Automatic'],
    ...HARDWARE.filter(([id]) => hardware?.encoders.some((e) => e.name === `${codec}_${id}` && e.verified)),
    ['software', 'Software (CPU)'],
  ]
  const start = async () => {
    setBusy(true)
    setError('')
    const [num, den] = rate.split('/').map(Number)
    try {
      const editor = useEditor.getState()
      if (editor.source.kind !== 'core') await editor.saveToCore(fileName(name), name.trim())
      await useEditor.getState().startRender({
        file: fileName(name, format), codec: codec as 'h264' | 'hevc',
        encoder: encoder === 'auto' || encoder === 'software' ? encoder : `${codec}_${encoder}`,
        ...(quality === 'custom' ? { videoBitrate: Math.round(bitrate * 1e6) } : { quality }),
        ...(size !== 'project' && { shortSide: short }),
        ...(rate !== 'project' && { fps: { num, den } }),
      })
      openDialog('queue')
    } catch (e) {
      setError(errorText(e))
      setBusy(false)
    }
  }
  return (
    <Modal title="Export" onClose={close} footer={<><Button onClick={close}>Cancel</Button><Button variant="solid" disabled={!ready || busy || !name.trim()} onClick={() => void start()}>{busy ? 'Starting' : source.kind === 'core' ? 'Export' : 'Save and export'}</Button></>}>
      {!ready && <div className="pb-2"><Note tone="warn">Export needs the PKV core with the native render engine. Start pkv-server, and build the engine with scripts/build.ps1 if it is missing.</Note></div>}
      {ready && source.kind === 'core' && !frameFailed && (
        <figure className="pb-3">
          <img src={api.frameUrl(source.file, at, 360, project.revision)} alt="Exported picture at the playhead" onError={() => setFrameFailed(true)}
            className="mx-auto max-h-44 rounded bg-black" style={{ aspectRatio: `${width} / ${height}` }} />
          <figcaption className="pt-1 text-center text-[11px] text-dim">Drawn by the render engine at {timecode(project.settings, at)}</figcaption>
        </figure>
      )}
      <Field label="File name" hint="Saved in the workspace's exports folder"><TextInput aria-label="File name" className="w-56" maxLength={100} value={name} onChange={(e) => setName(e.target.value)} /></Field>
      <Field label="Format"><Select label="Format" className="w-56" value={format} onChange={setFormat} options={options([['mp4', 'MP4'], ['mov', 'MOV']])} /></Field>
      <Field label="Resolution" hint={`${even(width)}×${even(height)}`}>
        <Select label="Resolution" className="w-56" value={size} onChange={setSize} options={options([['project', 'Same as the project'], ['720', '720p'], ['1080', '1080p'], ['1440', '1440p'], ['2160', '4K']])} />
      </Field>
      <Field label="Frame rate">
        <Select label="Frame rate" className="w-56" value={rate} onChange={setRate} options={[{ value: 'project', label: `Same as the project, ${fpsLabel(project.settings.fps)} fps` }, ...RATES.map((r) => ({ value: rateKey(r), label: `${fpsLabel(r)} fps` }))]} />
      </Field>
      <Field label="Codec"><Select label="Codec" className="w-56" value={codec} onChange={(v) => { setCodec(v); setEncoder('auto') }} options={CODECS} /></Field>
      <Field label="Encoder" hint={encoder === 'auto' ? 'Uses the graphics chip if it works, otherwise the CPU' : undefined}>
        <Select label="Encoder" className="w-56" value={encoder} onChange={setEncoder} options={options(encoders)} />
      </Field>
      <Field label="Quality"><Select label="Quality" className="w-56" value={quality} onChange={setQuality} options={QUALITIES} /></Field>
      {quality === 'custom' && <Field label="Video bitrate"><NumberInput label="Video bitrate" className="w-24" value={bitrate} min={1} max={200} unit="Mbps" onChange={setBitrate} /></Field>}
      <Field label="Duration"><span className="font-mono">{timecode(project.settings, projectEnd(project))}</span></Field>
      {error && <p className="pt-2 text-danger">{error}</p>}
    </Modal>
  )
}

const minutes = (ms: number) => (ms < 60_000 ? `${Math.max(1, Math.round(ms / 1000))} s` : `${Math.floor(ms / 60_000)} min ${Math.round((ms % 60_000) / 1000)} s`)

function describe(j: RenderJob) {
  switch (j.state) {
    case 'queued': return 'Waiting for its turn'
    case 'running': return `Frame ${j.framesDone} of ${j.framesTotal}${j.encoder ? `, ${j.encoder}` : ''}${j.remainingMs ? `, about ${minutes(j.remainingMs)} left` : ''}`
    case 'verifying': return 'Checking the finished file'
    case 'cancelled': return 'Cancelled'
    case 'failed': return j.error ?? 'Failed'
    case 'done': {
      const r = j.result!
      return `${r.file.width}×${r.file.height}, ${fpsLabel(r.file.fps)} fps, ${(r.file.sizeBytes / 1e6).toFixed(1)} MB. Drawn on the ${j.renderer === 'cpu' ? 'CPU' : 'GPU'}, encoded with ${j.encoder} in ${minutes(r.elapsedMs)}${r.note ? `. ${r.note}` : ''}`
    }
  }
}

function Queue() {
  const [jobs, setJobs] = useState<RenderJob[]>()
  const [error, setError] = useState('')
  useEffect(() => {
    let timer = 0
    let stopped = false
    const poll = async () => {
      try {
        const next = await api.renders()
        if (stopped) return
        setJobs(next)
        setError('')
      } catch (e) {
        if (!stopped) setError(errorText(e))
      }
      if (!stopped) timer = window.setTimeout(poll, 700)
    }
    void poll()
    return () => {
      stopped = true
      clearTimeout(timer)
    }
  }, [])
  return (
    <Modal title="Render queue" onClose={close} footer={<Button variant="outline" onClick={() => openDialog('export')}>Add export</Button>}>
      {error && <p className="pb-2 text-danger">{error}</p>}
      {jobs && !jobs.length && <p className="py-4 text-center text-dim">The queue is empty.</p>}
      {[...(jobs ?? [])].reverse().map((j) => {
        const active = j.state === 'queued' || j.state === 'running' || j.state === 'verifying'
        return (
          <div key={j.id} className="border-b border-line py-2">
            <div className="flex items-center gap-3">
              <span className="min-w-0 flex-1">
                <span className="block truncate">{j.output.split('/').pop()}</span>
                <span className={cn('block text-[11px]', j.state === 'failed' ? 'text-danger' : 'text-dim')}>{describe(j)}</span>
              </span>
              {active && <Button onClick={() => void api.cancelRender(j.id).catch((e) => setError(errorText(e)))}>Cancel</Button>}
              {j.state === 'done' && <a className="rounded px-2 py-1 text-accent hover:underline" href={api.renderUrl(j.id)} target="_blank" rel="noreferrer">Play</a>}
            </div>
            {active && <progress aria-label={`Progress of ${j.output}`} className="mt-1.5 h-1 w-full accent-accent" max={j.framesTotal} value={j.framesDone} />}
          </div>
        )
      })}
      {!!jobs?.length && <p className="pt-3 text-dim">Files are in the workspace's exports folder. Exports continue when this window is closed.</p>}
    </Modal>
  )
}

function Performance() {
  const profile = useUi((s) => s.profile)
  const perf = performanceOf(useUi())
  const choices: [Profile, string, string][] = [
    ...(['low', 'balanced', 'high'] as const).map((p): [Profile, string, string] => [p, PROFILES[p].name, PROFILES[p].detail]),
    ['custom', 'Custom', 'Uses the values below.'],
  ]
  return (
    <Modal wide title="Hardware and performance" onClose={close}>
      <div className="grid gap-6 sm:grid-cols-2">
        <div>
          <div role="radiogroup" aria-label="Performance profile" className="space-y-1.5 pb-3">
            {choices.map(([id, name, detail]) => (
              <button key={id} type="button" role="radio" aria-checked={profile === id} onClick={() => (id === 'custom' ? customize({}) : useUi.setState({ profile: id }))}
                className={cn('block w-full rounded border border-line px-3 py-2 text-left hover:bg-raised', profile === id && 'border-accent bg-raised')}>
                <span className="block font-medium">{name}</span><span className="text-[11px] text-dim">{detail}</span>
              </button>
            ))}
          </div>
          <Field label="Preview resolution"><Select label="Preview resolution" className="w-24" value={String(perf.previewHeight)} onChange={(v) => customize({ previewHeight: Number(v) })} options={[240, 360, 540, 720, 1080].map((v) => ({ value: String(v), label: `${v}p` }))} /></Field>
          <Field label="Preview frame rate"><Select label="Preview frame rate" className="w-24" value={String(perf.previewFps)} onChange={(v) => customize({ previewFps: Number(v) })} options={[15, 24, 30, 60].map((v) => ({ value: String(v), label: `${v} fps` }))} /></Field>
          <Field label="Timeline thumbnails"><Switch label="Timeline thumbnails" checked={perf.thumbnails} onChange={(thumbnails) => customize({ thumbnails })} /></Field>
          <Field label="Audio waveforms"><Switch label="Audio waveforms" checked={perf.waveforms} onChange={(waveforms) => customize({ waveforms })} /></Field>
          <p className="pt-1 text-[11px] text-dim">These settings affect this browser preview. Proxy, cache and worker limits arrive with the native engine.</p>
        </div>
        <div><h3 className="pb-2 font-medium">This computer</h3><HardwareTable /></div>
      </div>
    </Modal>
  )
}

function Providers() {
  const [list, setList] = useState<Provider[]>()
  const [error, setError] = useState('')
  useEffect(() => void api.providers().then(setList, (e) => setError(errorText(e))), [])
  return (
    <Modal title="AI providers" onClose={close}>
      <p className="text-dim">A model only proposes edits. Nothing changes until you approve its plan. Keys are encrypted for your Windows account by the PKV core and never shown here again.</p>
      {error && <Note tone="warn">{error}</Note>}
      {list?.map((p) => <ProviderForm key={p.id} provider={p} onSaved={(next) => setList((all) => all?.map((x) => (x.id === next.id ? next : x)))} />)}
    </Modal>
  )
}

const CONFIG = {
  'Claude Code': `claude mcp add pkv-ai-studio -- "$env:LOCALAPPDATA\\PKV-AI-Studio\\Build\\pkv-mcp.exe" --workspace "$env:LOCALAPPDATA\\PKV-AI-Studio\\Projects"`,
  'Codex CLI': `codex mcp add pkv-ai-studio -- "$env:LOCALAPPDATA\\PKV-AI-Studio\\Build\\pkv-mcp.exe" --workspace "$env:LOCALAPPDATA\\PKV-AI-Studio\\Projects"`,
}

function Mcp() {
  const copy = (text: string) => navigator.clipboard.writeText(text).then(() => useEditor.getState().notify('Copied'), () => useEditor.getState().notify('Copying was blocked. Select the text instead.', true))
  return (
    <Modal title="MCP configuration" onClose={close}>
      <p className="pb-3 text-dim">AI clients start pkv-mcp themselves and edit projects through the same core as this interface. Run one of these in PowerShell:</p>
      {Object.entries(CONFIG).map(([client, command]) => (
        <div key={client} className="pb-3">
          <div className="flex items-center justify-between pb-1"><h3 className="font-medium">{client}</h3><Button variant="outline" className="h-6" onClick={() => void copy(command)}>Copy</Button></div>
          <pre className="selectable rounded border border-line bg-bg p-2.5 font-mono text-[11px] break-all whitespace-pre-wrap">{command}</pre>
        </div>
      ))}
      <Note>Clients can only open projects and media inside the workspace folder. These commands have not been tested with either client yet.</Note>
    </Modal>
  )
}

const Shortcuts = () => (
  <Modal title="Keyboard shortcuts" onClose={close}>
    <dl className="sm:columns-2 sm:gap-8">
      {SHORTCUTS.map((s) => (
        <div key={s.keys} className="flex h-7 break-inside-avoid items-center justify-between border-b border-line"><dt>{s.label}</dt><dd className="font-mono text-[11px] text-dim">{s.keys}</dd></div>
      ))}
      {[['Zoom timeline', 'Ctrl+Wheel'], ['Scroll timeline', 'Alt+Wheel'], ['Add to selection', 'Ctrl+Click']].map(([l, k]) => (
        <div key={l} className="flex h-7 break-inside-avoid items-center justify-between border-b border-line"><dt>{l}</dt><dd className="font-mono text-[11px] text-dim">{k}</dd></div>
      ))}
    </dl>
  </Modal>
)

function Templates() {
  const apply = useTemplate()
  return (
    <Modal wide title="Template library" onClose={close}>
      <p className="pb-3 text-dim">Templates open as demo projects with editable clips, titles and effects. All footage and music is original.</p>
      <div className="grid gap-4 sm:grid-cols-2">
        {TEMPLATES.map((t) => (
          <div key={t.id}>
            <video src={`/demo/${t.poster}.mp4#t=3`} preload="metadata" muted loop playsInline className="aspect-video w-full rounded border border-line object-cover"
              onMouseEnter={(e) => void e.currentTarget.play().catch(() => undefined)} onMouseLeave={(e) => e.currentTarget.pause()} />
            <div className="flex items-start justify-between gap-3 pt-2"><div><h3 className="font-medium">{t.name}</h3><p className="text-[11px] text-dim">{t.description}</p></div><Button variant="outline" onClick={() => apply(t)}>Use</Button></div>
          </div>
        ))}
      </div>
    </Modal>
  )
}

function Preferences() {
  const ui = useUi()
  const reset = () => {
    const { open, notify } = useEditor.getState()
    open(TEMPLATES[0].build(), { kind: 'demo' })
    notify('The demo project was restored. Undo returns to your previous project.')
  }
  const row = (label: string, control: ReactNode, hint?: string) => <Field label={label} hint={hint}>{control}</Field>
  return (
    <Modal title="Preferences" onClose={close}>
      {row('Theme', <Select label="Theme" className="w-32" value={ui.theme} onChange={(v) => useUi.setState({ theme: v as 'dark' | 'light' })} options={[{ value: 'dark', label: 'Dark' }, { value: 'light', label: 'Light' }]} />)}
      {row('Timeline snapping', <Switch label="Timeline snapping" checked={ui.snapping} onChange={(snapping) => useUi.setState({ snapping })} />)}
      {row('Ripple editing', <Switch label="Ripple editing" checked={ui.ripple} onChange={(ripple) => useUi.setState({ ripple })} />)}
      {row('Engine frame when paused', <Switch label="Engine frame when paused" checked={ui.exactStills} onChange={(exactStills) => useUi.setState({ exactStills })} />)}
      {row('Preview copies of videos above 720p', <Switch label="Preview copies of videos above 720p" checked={ui.proxies} onChange={(proxies) => useUi.setState({ proxies })} />)}
      {row('Show welcome screen at startup', <Switch label="Show welcome screen at startup" checked={ui.welcomeOnStart} onChange={(welcomeOnStart) => useUi.setState({ welcomeOnStart })} />)}
      {row('Panel sizes', <Button variant="outline" onClick={() => useUi.setState({ layout: { left: 330, right: 300, timeline: 300, terminal: 210, assistant: 320 } })}>Reset layout</Button>)}
      {row('Demo project', <Button variant="outline" onClick={reset}>Restore demo</Button>, 'Opens the original Island Journey project')}
      {row('Performance', <Button variant="outline" onClick={() => openDialog('performance')}>Open</Button>)}
    </Modal>
  )
}

const About = () => (
  <Modal title="About PKV AI Studio" onClose={close}>
    <div className="space-y-2">
      <p>PKV AI Studio by PKV TECHNOLOGIES, development build 0.1.0.</p>
      <p className="text-dim">Working now: timeline editing, browser preview, and saved projects through the Go core.</p>
      <p className="text-dim">Not built yet: speech recognition, scene detection and background removal.</p>
    </div>
  </Modal>
)
