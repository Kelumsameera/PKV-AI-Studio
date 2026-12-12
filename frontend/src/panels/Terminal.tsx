import { X } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { execute, runCommand, validate } from '@/backend/terminal'
import { Button, cn, IconButton } from '@/components/ui'
import type { Operation } from '@/model/types'
import { errorText, useEditor } from '@/state/editor'
import { openDialog, useUi } from '@/state/ui'
import { HardwareTable } from './Hardware'

const TABS = ['Terminal', 'Script', 'Logs', 'Hardware', 'Connections'] as const

interface Line {
  command: string
  output: string
  error?: boolean
}
// Kept outside the component so closing the panel does not lose the session.
let lines: Line[] = []
let past: string[] = []
let script = `{
  "operations": [
    { "op": "track.add", "params": { "id": "extra", "kind": "video", "name": "Extra" } }
  ]
}`

export default function Terminal() {
  const [tab, setTab] = useState<(typeof TABS)[number]>('Terminal')
  return (
    <section aria-label="Developer panel" className="flex h-full min-h-0 flex-col bg-panel">
      <div role="tablist" aria-label="Developer tools" className="flex h-8 shrink-0 items-center border-b border-line px-2">
        {TABS.map((t) => (
          <button key={t} type="button" role="tab" aria-selected={t === tab} onClick={() => setTab(t)}
            className={cn('h-8 border-b-2 border-transparent px-2.5 text-dim hover:text-text', t === tab && 'border-accent text-text')}>{t}</button>
        ))}
        <div className="flex-1" />
        <IconButton label="Close developer panel" size="small" onClick={() => useUi.setState({ terminalOpen: false })}><X /></IconButton>
      </div>
      <div role="tabpanel" className="min-h-0 flex-1 overflow-hidden">
        {tab === 'Terminal' && <Console />}
        {tab === 'Script' && <Script />}
        {tab === 'Logs' && <Logs />}
        {tab === 'Hardware' && <div className="h-full overflow-y-auto p-3"><HardwareTable /></div>}
        {tab === 'Connections' && <Connections />}
      </div>
    </section>
  )
}

function Console() {
  const [, refresh] = useState(0)
  const [value, setValue] = useState('')
  const [busy, setBusy] = useState(false)
  const at = useRef(past.length)
  const view = useRef<HTMLDivElement>(null)
  const input = useRef<HTMLInputElement>(null)
  useEffect(() => {
    if (view.current) view.current.scrollTop = view.current.scrollHeight
  })

  const submit = async () => {
    const command = value.trim()
    if (!command || busy) return
    setValue('')
    past = [...past.filter((c) => c !== command), command].slice(-100)
    at.current = past.length
    if (command === 'clear') {
      lines = []
      return refresh((n) => n + 1)
    }
    setBusy(true)
    const { output, error } = await runCommand(command)
    lines = [...lines, { command, output: typeof output === 'string' ? output : JSON.stringify(output, null, 2), error }].slice(-100)
    setBusy(false)
    requestAnimationFrame(() => input.current?.focus())
  }
  return (
    <div ref={view} className="h-full overflow-y-auto p-2.5 font-mono text-[12px]" onClick={() => !getSelection()?.toString() && input.current?.focus()}>
      {!lines.length && <p className="pb-2 text-dim">PKV commands only, not a system shell. Type help to see them.</p>}
      {lines.map((l, i) => (
        <div key={i} className="selectable pb-2">
          <div><span className="text-teal">pkv&gt;</span> {l.command}</div>
          <pre className={cn('max-h-72 overflow-auto whitespace-pre-wrap text-dim', l.error && 'text-danger')}>{l.output}</pre>
        </div>
      ))}
      <label className="flex gap-1.5">
        <span className="text-teal">pkv&gt;</span>
        <input
          ref={input}
          autoFocus
          aria-label="PKV command"
          spellCheck={false}
          autoComplete="off"
          disabled={busy}
          className="flex-1 bg-transparent outline-none"
          value={value}
          onChange={(e) => setValue(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') void submit()
            const move = e.key === 'ArrowUp' ? -1 : e.key === 'ArrowDown' ? 1 : 0
            if (!move) return
            e.preventDefault()
            at.current = Math.min(past.length, Math.max(0, at.current + move))
            setValue(past[at.current] ?? '')
          }}
        />
      </label>
    </div>
  )
}

function Script() {
  const [text, setText] = useState(script)
  const [result, setResult] = useState<{ text: string; error?: boolean }>()
  const go = async (action: (ops: Operation[]) => Promise<unknown>) => {
    try {
      const parsed = JSON.parse(text) as { operations?: Operation[] }
      if (!Array.isArray(parsed.operations)) throw new Error('the script needs an "operations" list')
      setResult({ text: JSON.stringify(await action(parsed.operations.map((o) => ({ op: o.op, params: o.params ?? {} }))), null, 2) })
    } catch (e) {
      setResult({ text: errorText(e), error: true })
    }
  }
  return (
    <div className="flex h-full min-h-0">
      <textarea aria-label="Editing script" spellCheck={false} value={text} onChange={(e) => setText((script = e.target.value))}
        className="min-w-0 flex-1 resize-none bg-bg p-2.5 font-mono outline-none" />
      <div className="flex w-2/5 flex-col border-l border-line">
        <div className="flex shrink-0 gap-1.5 border-b border-line p-1.5">
          <Button variant="outline" onClick={() => void go(validate)}>Validate</Button>
          <Button variant="solid" onClick={() => void go((ops) => execute(ops, 'Run editing script'))}>Execute</Button>
        </div>
        <pre className={cn('selectable min-h-0 flex-1 overflow-auto p-2.5 font-mono whitespace-pre-wrap text-dim', result?.error && 'text-danger')}>
          {result?.text ?? 'The same format as pkv-video script execute. All operations apply together, or none do.'}
        </pre>
      </div>
    </div>
  )
}

function Logs() {
  const log = useEditor((s) => s.log)
  return (
    <div className="selectable h-full overflow-y-auto p-2.5 font-mono">
      <p className="pb-1 text-dim">Editing and export activity. Progress is in File, Render queue.</p>
      {log.map((l) => <div key={l.id} className={cn(l.level === 'error' && 'text-danger')}><span className="text-faint">{l.time}</span> {l.text}</div>)}
    </div>
  )
}

function Connections() {
  const core = useEditor((s) => s.core)
  const engine = useEditor((s) => s.engine)
  const rows = [
    ['PKV core API', core === 'online' ? 'Connected' : core === 'checking' ? 'Checking' : 'Not running. Start pkv-server.', core === 'online'],
    ['MCP server', 'Started by each AI client over stdio, so its status is not visible here.', undefined],
    ['Native render engine', engine ? 'Ready' : 'Not found. Run scripts/build.ps1.', engine],
    ['Python AI worker', 'Not built yet', false],
  ] as const
  return (
    <div className="h-full overflow-y-auto p-3">
      {rows.map(([name, detail, ok]) => (
        <div key={name} className="flex items-center gap-2 border-b border-line py-2">
          <span className={cn('size-2 rounded-full bg-faint', ok && 'bg-teal', ok === false && 'bg-warn')} />
          <span className="w-40">{name}</span><span className="text-dim">{detail}</span>
        </div>
      ))}
      <Button variant="outline" className="mt-3" onClick={() => openDialog('mcp')}>MCP configuration</Button>
    </div>
  )
}
