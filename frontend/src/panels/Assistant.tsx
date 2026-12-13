import { Check, CircleAlert, LoaderCircle, Play, Settings2, Sparkles, Square, TriangleAlert, X } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { api, type AiEntry, type AiMode, type AiPlan, type Provider, type Warmth } from '@/backend/api'
import { Button, IconButton, Note, Select } from '@/components/ui'
import type { Operation } from '@/model/types'
import { errorText, useEditor } from '@/state/editor'
import { transport } from '@/state/transport'
import { openDialog, useUi } from '@/state/ui'

const MODES: { id: AiMode; label: string; about: string; examples: string[] }[] = [
  { id: 'quick', label: 'Quick Edit', about: 'Fixed rules, no AI. Looks, effects, transitions, speed, ramps and reverse on the selected, first, last or all clips. Instant.',
    examples: ['Add whip transitions to all clips', 'Golden light look on the selected clip', 'Slow motion and vignette on the first clip', 'Hero moment speed ramp on the last clip'] },
  { id: 'smart', label: 'AI Smart Edit', about: 'A model plans the edit from your words. It sees a short outline of the project and only the operations your request needs.',
    examples: ['Add flash transitions between all clips', 'Give the selected clip a slow-motion speed ramp', 'Add warm cinematic color grading to everything', 'Add slow push-in camera moves to every clip'] },
  { id: 'director', label: 'AI Cinematic Director', about: 'Measures every video and sound (scene cuts, motion, brightness, level), then plans a complete edit in stages: storyboard, transitions, camera moves, grade, sound and titles.',
    examples: ['Create a cinematic tourism advertisement from the imported footage with an intro and outro', 'Cut a 30 second teaser from the best shots with music'] },
]
const CHOSEN = 'pkv.ai-provider'
const MODE = 'pkv.ai-mode'
const seconds = (ms?: number) => `${((ms ?? 0) / 1000).toFixed(1)} s`
/** Operations that remove work, shown before the user approves a plan. */
const REMOVES = /\.(delete|remove)$/

const Operations = ({ list }: { list: Operation[] }) => (
  <details className="text-[11px] text-dim">
    <summary>{list.length} {list.length === 1 ? 'operation' : 'operations'}</summary>
    <pre className="selectable max-h-40 overflow-auto py-1 font-mono">{list.map((o) => `${o.op} ${JSON.stringify(o.params)}`).join('\n')}</pre>
  </details>
)

export default function Assistant() {
  const source = useEditor((s) => s.source)
  const core = useEditor((s) => s.core)
  const dialog = useUi((s) => s.dialog)
  const file = source.kind === 'core' ? source.file : undefined
  const [providers, setProviders] = useState<Provider[]>()
  const [chosen, setChosen] = useState(() => localStorage.getItem(CHOSEN) ?? 'ollama')
  const [mode, setMode] = useState<AiMode>(() => (localStorage.getItem(MODE) as AiMode) || 'smart')
  const [warmth, setWarmth] = useState<Warmth & { model?: string; failed?: string }>()
  const [prompt, setPrompt] = useState('')
  const [work, setWork] = useState<{ attempt: number; text: string; stage?: string }>()
  const [plan, setPlan] = useState<AiPlan>()
  const [applying, setApplying] = useState(false)
  const [done, setDone] = useState('')
  const [error, setError] = useState('')
  const [history, setHistory] = useState<AiEntry[]>([])
  const abort = useRef<AbortController>(undefined)

  // Reloads after the provider dialog closes.
  useEffect(() => {
    if (core === 'online' && !dialog) api.providers().then(setProviders, (e) => setError(errorText(e)))
  }, [core, dialog])
  const loadHistory = () => void (file && api.aiHistory(file).then(setHistory, () => undefined))
  useEffect(() => {
    setPlan(undefined)
    setHistory([])
    loadHistory()
    return () => abort.current?.abort()
  }, [file])

  const provider = providers?.find((p) => p.id === chosen)
  const missing = !provider ? undefined : provider.needsKey && !provider.hasKey ? `${provider.name} needs an API key.` : !provider.model ? `Choose a model for ${provider.name}.` : undefined
  const ready = !!file && core === 'online' && (mode === 'quick' || (!!provider && !missing))
  const current = MODES.find((m) => m.id === mode)!

  // Loads a local model while the user types, so the first plan does not wait for it.
  useEffect(() => {
    if (mode === 'quick' || !provider?.local || !provider.model || missing || core !== 'online' || warmth?.model === provider.model) return
    setWarmth({ ready: false, model: provider.model })
    api.warm(provider.id).then((w) => setWarmth({ ...w, model: provider.model }), (e) => setWarmth({ ready: false, model: provider.model, failed: errorText(e) }))
  }, [mode, provider, missing, core, warmth?.model])

  const ask = async (text: string) => {
    if (!text.trim() || !ready || work) return
    setPrompt(text)
    setPlan(undefined)
    setDone('')
    setError('')
    setWork({ attempt: 1, text: '' })
    abort.current = new AbortController()
    try {
      await useEditor.getState().settle()
      await api.plan(file, { provider: chosen, prompt: text, selection: useEditor.getState().selection, playheadUs: Math.round(transport.timeUs), mode }, (e) => {
        if (e.type === 'stage') setWork({ attempt: 1, text: '', stage: e.text })
        else if (e.type === 'attempt') setWork({ attempt: e.attempt ?? 1, text: '' })
        else if (e.type === 'text') setWork((w) => w && { ...w, text: w.text + e.text })
        else if (e.type === 'plan') setPlan(e.plan)
        else setError(e.text ?? 'The plan failed')
      }, abort.current.signal)
    } catch (e) {
      if (!abort.current.signal.aborted) setError(errorText(e))
    } finally {
      setWork(undefined)
    }
  }
  const approve = async () => {
    if (!plan) return
    setApplying(true)
    try {
      await useEditor.getState().applyPlan(plan)
      setDone(plan.summary || 'The plan was applied')
      setPlan(undefined)
      setPrompt('')
    } catch (e) {
      setError(`${errorText(e)}. Nothing was changed.`)
    } finally {
      setApplying(false)
      loadHistory()
    }
  }
  const removes = plan?.steps.flatMap((s) => s.operations).filter((o) => REMOVES.test(o.op)).length ?? 0

  return (
    <section aria-label="AI assistant" className="flex h-full min-h-0 flex-col bg-panel">
      <div className="flex h-10 shrink-0 items-center gap-1.5 border-b border-line px-2">
        <Sparkles className="ml-1 size-3.5 text-teal" />
        <span className="flex-1 font-medium">AI assistant</span>
        <IconButton label="AI provider settings" size="small" onClick={() => openDialog('ai-providers')}><Settings2 /></IconButton>
        <IconButton label="Close assistant" size="small" onClick={() => useUi.setState({ assistantOpen: false })}><X /></IconButton>
      </div>
      <div className="min-h-0 flex-1 space-y-3 overflow-y-auto p-3">
        <div role="radiogroup" aria-label="Assistant mode" className="grid grid-cols-3 gap-1">
          {MODES.map((m) => (
            <button key={m.id} type="button" role="radio" aria-checked={m.id === mode} onClick={() => { setMode(m.id); localStorage.setItem(MODE, m.id); setPlan(undefined) }}
              className={`rounded border px-1 py-1.5 text-[11px] leading-tight ${m.id === mode ? 'border-accent bg-raised text-text' : 'border-line text-dim hover:text-text'}`}>{m.label}</button>
          ))}
        </div>
        <p className="text-[11px] text-dim">{current.about}</p>
        {mode !== 'quick' && <Select label="AI provider" className="w-full" value={chosen} onChange={(v) => { setChosen(v); localStorage.setItem(CHOSEN, v) }}
          options={(providers ?? []).map((p) => ({ value: p.id, label: p.model ? `${p.name}: ${p.model}` : p.name }))} />}
        {mode !== 'quick' && provider?.local && warmth && warmth.model === provider.model && (
          <p className="text-[11px] text-dim" aria-live="polite">{warmth.failed ? `The model could not be loaded: ${warmth.failed}`
            : !warmth.ready ? 'Loading the model' : `Model loaded${warmth.loadMs ? ` in ${seconds(warmth.loadMs)}` : ''}${warmth.sizeBytes ? `, ${(warmth.sizeBytes / 2 ** 30).toFixed(1)} GB, ${warmth.gpuBytes ? `${Math.round((100 * warmth.gpuBytes) / warmth.sizeBytes)}% on the graphics chip` : 'on the processor'}` : ''}.`}</p>
        )}
        {core !== 'online' ? <Note tone="warn">The PKV core is not running, so the assistant is off.</Note>
          : !file ? <div className="space-y-2"><Note>The assistant edits project files. Save this demo as a file first.</Note><Button variant="outline" onClick={() => openDialog('save')}>Save as project file</Button></div>
          : mode !== 'quick' && missing ? <div className="space-y-2"><Note tone="warn">{missing}</Note><Button variant="outline" onClick={() => openDialog('ai-providers')}>Open AI provider settings</Button></div>
          : mode !== 'quick' && provider && <p className="text-[11px] text-dim">{provider.local ? 'This model runs on your computer. The project stays here.' : `Your request and the timeline, including names and text, are sent to ${provider.name}. Media files are not.`}</p>}

        {work && (
          <div className="rounded border border-line">
            <div className="flex items-center gap-2 border-b border-line bg-raised px-2.5 py-2">
              <LoaderCircle className="size-3.5 animate-spin text-accent" />
              <span className="flex-1" aria-live="polite">{work.stage ?? (work.attempt > 1 ? `Correcting the plan, attempt ${work.attempt} of 3` : work.text ? 'Writing the plan' : 'Reading the project')}</span>
              <Button variant="outline" className="h-6" onClick={() => abort.current?.abort()}><Square />Stop</Button>
            </div>
            <pre className="max-h-40 overflow-hidden p-2.5 font-mono text-[11px] break-all whitespace-pre-wrap text-dim">{work.text.slice(-700)}</pre>
          </div>
        )}
        {error && <Note tone="warn">{error}</Note>}
        {done && <p className="flex gap-2 text-teal"><Check className="mt-0.5 size-3.5 shrink-0" />{done}. Ctrl+Z undoes all of it.</p>}

        {plan && (
          <div className="rounded border border-line">
            <p className="selectable border-b border-line bg-raised px-2.5 py-2">{plan.summary || plan.prompt}</p>
            <ol>
              {plan.steps.map((s, i) => <li key={i} className="space-y-0.5 border-b border-line px-2.5 py-2"><div>{i + 1}. {s.label}</div><Operations list={s.operations} /></li>)}
              {plan.unavailable.map((u) => <li key={u} className="flex gap-2 border-b border-line px-2.5 py-2 text-warn"><CircleAlert className="mt-0.5 size-3.5 shrink-0" />{u}</li>)}
            </ol>
            {removes > 0 && <p className="flex gap-2 border-b border-line px-2.5 py-2 text-danger"><TriangleAlert className="mt-0.5 size-3.5 shrink-0" />This plan removes something in {removes} {removes === 1 ? 'operation' : 'operations'}.</p>}
            <p className="px-2.5 pt-2 text-[11px] text-dim">{plan.mode === 'quick'
              ? `Made by fixed rules, no AI. Checked against the project in ${plan.elapsedMs} ms.`
              : `AI plan from ${plan.model}, checked against the project. ${seconds(plan.elapsedMs)} in all${plan.usage.firstTokenMs ? `, first word after ${seconds(plan.usage.firstTokenMs)}` : ''}${plan.usage.promptMs ? `, reading ${seconds(plan.usage.promptMs)}` : ''}${plan.usage.generateMs && plan.usage.output ? `, ${(plan.usage.output / (plan.usage.generateMs / 1000)).toFixed(1)} tokens/s` : ''}. ${plan.usage.input} in, ${plan.usage.output} out, ${plan.attempts} ${plan.attempts === 1 ? 'attempt' : 'attempts'}, ${plan.offered} operations offered.`}</p>
            <div className="flex justify-end gap-1.5 p-2">
              <Button onClick={() => setPlan(undefined)}>Discard</Button>
              {plan.steps.length > 0 && <Button variant="solid" disabled={applying} onClick={() => void approve()}><Play />Approve and apply</Button>}
            </div>
          </div>
        )}

        {!plan && !work && ready && (
          <div>
            <h3 className="pb-1.5 text-dim">Example requests</h3>
            {current.examples.map((e) => <button key={e} type="button" onClick={() => setPrompt(e)} className="block w-full border-b border-line py-2 text-left hover:text-accent">{e}</button>)}
          </div>
        )}
        {history.length > 0 && (
          <div>
            <h3 className="pb-1 text-dim">History</h3>
            {history.map((h, i) => (
              <div key={i} className="border-b border-line py-1.5">
                <button type="button" onClick={() => setPrompt(h.prompt)} className="block w-full truncate text-left hover:text-accent">{h.prompt}</button>
                <p className={h.error ? 'text-[11px] text-danger' : 'text-[11px] text-dim'}>{new Date(h.time).toLocaleString()}, {h.model}. {h.error ? `Not applied: ${h.error}` : `Applied as revision ${h.revision}`}</p>
                <Operations list={h.operations} />
              </div>
            ))}
          </div>
        )}
      </div>
      <form className="shrink-0 border-t border-line p-2" onSubmit={(e) => { e.preventDefault(); void ask(prompt) }}>
        <textarea aria-label="Describe an edit" rows={3} value={prompt} placeholder="Describe the edit you want" onChange={(e) => setPrompt(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !e.shiftKey) {
              e.preventDefault()
              void ask(prompt)
            }
          }}
          className="w-full resize-none rounded border border-line bg-bg p-2 outline-none placeholder:text-faint focus:border-accent" />
        <Button type="submit" variant="solid" className="mt-1 w-full" disabled={!ready || !prompt.trim() || !!work}>Create plan</Button>
      </form>
    </section>
  )
}

/** One provider's settings. A saved key is never shown or sent back here. */
export function ProviderForm({ provider, onSaved }: { provider: Provider; onSaved: (p: Provider) => void }) {
  const [endpoint, setEndpoint] = useState(provider.endpoint ?? '')
  const [key, setKey] = useState('')
  const [models, setModels] = useState<string[]>([])
  const [status, setStatus] = useState<{ text: string; bad?: boolean }>()
  const save = async (change: Parameters<typeof api.configureProvider>[1]) => {
    try {
      const next = await api.configureProvider(provider.id, change)
      onSaved(next)
      return true
    } catch (e) {
      setStatus({ text: errorText(e), bad: true })
      return false
    }
  }
  const connect = async () => {
    setStatus({ text: 'Connecting' })
    const change = { ...(provider.endpoint !== undefined && endpoint !== provider.endpoint && { endpoint }), ...(key && { key }) }
    if (Object.keys(change).length && !(await save(change))) return
    setKey('')
    try {
      const list = (await api.models(provider.id)) ?? []
      setModels(list)
      setStatus({ text: list.length ? `Connected. ${list.length} models found.` : 'Connected, but no models are installed.' })
    } catch (e) {
      setStatus({ text: errorText(e), bad: true })
    }
  }
  const field = 'h-7 w-full rounded border border-line bg-bg px-2 outline-none focus:border-accent'
  const options = [...new Set([...(provider.model ? [provider.model] : []), ...models])]
  return (
    <form className="space-y-2 border-b border-line py-3 last:border-0" onSubmit={(e) => { e.preventDefault(); void connect() }}>
      <div className="flex items-center justify-between"><h3 className="font-medium">{provider.name}</h3><span className="text-[11px] text-dim">{provider.local ? 'Runs on this computer' : 'Sends the timeline to this service'}</span></div>
      {provider.endpoint !== undefined && <label className="block text-dim">Address<input className={field} value={endpoint} onChange={(e) => setEndpoint(e.target.value)} /></label>}
      {provider.id !== 'ollama' && (
        <label className="block text-dim">API key
          <span className="flex gap-1.5">
            <input type="password" autoComplete="off" className={field} value={key} placeholder={provider.hasKey ? 'Saved. Type to replace it' : 'Paste your key'} onChange={(e) => setKey(e.target.value)} />
            {provider.hasKey && <Button variant="outline" onClick={() => void save({ key: '' })}>Remove</Button>}
          </span>
        </label>
      )}
      <div className="flex items-center gap-2">
        {options.length > 0 && <Select label={`${provider.name} model`} className="min-w-0 flex-1" value={provider.model ?? 'none'} onChange={(model) => void save({ model })}
          options={[...(provider.model ? [] : [{ value: 'none', label: 'Choose a model', disabled: true }]), ...options.map((m) => ({ value: m, label: m }))]} />}
        <Button type="submit" variant="outline">Connect</Button>
      </div>
      <details className="text-dim">
        <summary>Limits</summary>
        <div className="grid grid-cols-3 gap-1.5 pt-1.5">
          {([['contextTokens', 'Context tokens', provider.local ? 'fits the prompt' : 'service default'], ['maxTokens', 'Answer tokens', provider.id === 'claude' ? '32000' : '2048'], ['timeoutSeconds', 'Time limit, s', '900']] as const).map(([k, label, hint]) => (
            <label key={k} className="block text-[11px]">{label}
              <input type="number" className={field} defaultValue={provider[k] || ''} placeholder={hint} onBlur={(e) => {
                const v = Math.round(Number(e.target.value)) || 0
                if (v !== (provider[k] ?? 0)) void save({ limits: { contextTokens: provider.contextTokens, maxTokens: provider.maxTokens, timeoutSeconds: provider.timeoutSeconds, [k]: v || undefined } })
              }} />
            </label>
          ))}
        </div>
      </details>
      {status && <p role="status" className={status.bad ? 'text-danger' : 'text-dim'}>{status.text}</p>}
    </form>
  )
}
