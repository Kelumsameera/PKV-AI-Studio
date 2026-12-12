import { Check, Circle, CircleAlert, LoaderCircle, Play, Settings2, Sparkles, X } from 'lucide-react'
import { useRef, useState } from 'react'
import { Button, cn, IconButton, Note, Select } from '@/components/ui'
import { EXAMPLES, planRequest, type Plan } from '@/dev/planner'
import { useEditor } from '@/state/editor'
import { openDialog, useUi } from '@/state/ui'

export const PROVIDERS = [
  { value: 'rules', label: 'Built-in rules (no AI)' },
  { value: 'openai', label: 'OpenAI' },
  { value: 'claude', label: 'Claude' },
  { value: 'gemini', label: 'Gemini' },
  { value: 'ollama', label: 'Ollama' },
]

type Status = 'waiting' | 'running' | 'done' | 'failed'
interface Run {
  prompt: string
  result: string
}

export default function Assistant() {
  const [provider, setProvider] = useState('rules')
  const [prompt, setPrompt] = useState('')
  const [plan, setPlan] = useState<Plan>()
  const [status, setStatus] = useState<Status[]>([])
  const [running, setRunning] = useState(false)
  const [history, setHistory] = useState<Run[]>([])
  const cancelled = useRef(false)
  const connected = provider === 'rules'

  const makePlan = (text: string) => {
    if (!text.trim() || !connected || running) return
    setPrompt(text)
    setPlan(planRequest(text, useEditor.getState().project))
    setStatus([])
  }
  const approve = async () => {
    if (!plan) return
    cancelled.current = false
    setRunning(true)
    const result: Status[] = plan.steps.map(() => 'waiting')
    for (let i = 0; i < plan.steps.length && !cancelled.current; i++) {
      result[i] = 'running'
      setStatus([...result])
      result[i] = (await useEditor.getState().run(plan.steps[i].ops, `Assistant: ${plan.steps[i].label}`)) ? 'done' : 'failed'
      setStatus([...result])
      if (result[i] === 'failed') break
    }
    setRunning(false)
    const done = result.filter((s) => s === 'done').length
    setHistory((h) => [{ prompt: plan.prompt, result: `${done} of ${plan.steps.length} steps applied` }, ...h].slice(0, 30))
  }
  const finished = !running && status.length > 0

  return (
    <section aria-label="AI assistant" className="flex h-full min-h-0 flex-col bg-panel">
      <div className="flex h-10 shrink-0 items-center gap-1.5 border-b border-line px-2">
        <Sparkles className="ml-1 size-3.5 text-teal" />
        <span className="flex-1 font-medium">AI assistant</span>
        <IconButton label="AI provider settings" size="small" onClick={() => openDialog('ai-providers')}><Settings2 /></IconButton>
        <IconButton label="Close assistant" size="small" onClick={() => useUi.setState({ assistantOpen: false })}><X /></IconButton>
      </div>
      <div className="min-h-0 flex-1 space-y-3 overflow-y-auto p-3">
        <Select label="AI provider" className="w-full" value={provider} onChange={setProvider} options={PROVIDERS} />
        {connected ? (
          <Note>No AI model is used here. Fixed keyword rules turn common requests into editing steps you can review.</Note>
        ) : (
          <Note tone="warn">{PROVIDERS.find((p) => p.value === provider)?.label} is not connected. The core has no provider adapter yet, so nothing is sent.</Note>
        )}

        {!plan && (
          <div>
            <h3 className="pb-1.5 text-dim">Example requests</h3>
            {EXAMPLES.map((e) => (
              <button key={e} type="button" disabled={!connected} onClick={() => makePlan(e)} className="block w-full border-b border-line py-2 text-left hover:text-accent disabled:opacity-40">{e}</button>
            ))}
          </div>
        )}

        {plan && (
          <div className="rounded border border-line">
            <p className="selectable border-b border-line bg-raised px-2.5 py-2">{plan.prompt}</p>
            <ol>
              {plan.steps.map((s, i) => (
                <li key={i} className="border-b border-line px-2.5 py-2">
                  <div className="flex gap-2"><StepIcon status={status[i]} /><span className="flex-1">{s.label}</span></div>
                  <details className="pl-5.5 text-[11px] text-dim">
                    <summary>{s.ops.length} {s.ops.length === 1 ? 'operation' : 'operations'}</summary>
                    <pre className="selectable max-h-40 overflow-auto py-1 font-mono">{s.ops.map((o) => `${o.op} ${JSON.stringify(o.params)}`).join('\n')}</pre>
                  </details>
                </li>
              ))}
              {plan.unavailable.map((u) => (
                <li key={u} className="flex gap-2 border-b border-line px-2.5 py-2 text-warn"><CircleAlert className="mt-0.5 size-3.5 shrink-0" />{u}</li>
              ))}
            </ol>
            <div className="flex justify-end gap-1.5 p-2">
              {running ? (
                <Button variant="outline" onClick={() => void (cancelled.current = true)}>Stop after this step</Button>
              ) : finished || !plan.steps.length ? (
                <Button variant="outline" onClick={() => { setPlan(undefined); setPrompt('') }}>New request</Button>
              ) : (
                <>
                  <Button onClick={() => setPlan(undefined)}>Cancel</Button>
                  <Button variant="solid" onClick={() => void approve()}><Play />Approve and apply</Button>
                </>
              )}
            </div>
          </div>
        )}

        {history.length > 0 && (
          <div>
            <h3 className="pb-1 text-dim">History</h3>
            {history.map((h, i) => (
              <button key={i} type="button" onClick={() => makePlan(h.prompt)} className="block w-full border-b border-line py-1.5 text-left hover:text-accent">
                <span className="block truncate">{h.prompt}</span><span className="text-[11px] text-dim">{h.result}. Each step can be undone.</span>
              </button>
            ))}
          </div>
        )}
      </div>
      <form className="shrink-0 border-t border-line p-2" onSubmit={(e) => { e.preventDefault(); makePlan(prompt) }}>
        <textarea
          aria-label="Describe an edit"
          rows={3}
          value={prompt}
          placeholder="Describe the edit you want"
          onChange={(e) => setPrompt(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !e.shiftKey) {
              e.preventDefault()
              makePlan(prompt)
            }
          }}
          className="w-full resize-none rounded border border-line bg-bg p-2 outline-none placeholder:text-faint focus:border-accent"
        />
        <Button type="submit" variant="solid" className="mt-1 w-full" disabled={!connected || !prompt.trim() || running}>Create plan</Button>
      </form>
    </section>
  )
}

function StepIcon({ status = 'waiting' }: { status?: Status }) {
  const Icon = { waiting: Circle, running: LoaderCircle, done: Check, failed: CircleAlert }[status]
  return <Icon aria-label={status} className={cn('mt-0.5 size-3.5 shrink-0 text-faint', status === 'running' && 'animate-spin text-accent', status === 'done' && 'text-teal', status === 'failed' && 'text-danger')} />
}
