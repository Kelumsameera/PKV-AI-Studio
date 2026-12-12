import { Component, lazy, Suspense, useEffect, type ReactNode } from 'react'
import { Button, cn, Resizer, TipProvider } from '@/components/ui'
import { Inspector } from '@/panels/Inspector'
import { Library } from '@/panels/Library'
import { Toolbar } from '@/panels/Toolbar'
import { Preview } from '@/preview/Preview'
import { useEditor } from '@/state/editor'
import { onKeyDown } from '@/state/shortcuts'
import { useUi } from '@/state/ui'
import { Timeline } from '@/timeline/Timeline'

const Assistant = lazy(() => import('@/panels/Assistant'))
const Terminal = lazy(() => import('@/panels/Terminal'))
const Dialogs = lazy(() => import('@/dialogs/Dialogs'))

export function App() {
  const { left, right, timeline, terminal, assistant } = useUi((s) => s.layout)
  const resize = useUi((s) => s.resize)
  const assistantOpen = useUi((s) => s.assistantOpen)
  const terminalOpen = useUi((s) => s.terminalOpen)
  const dialog = useUi((s) => s.dialog)

  useEffect(() => {
    const { checkCore, syncCore } = useEditor.getState()
    void checkCore()
    const timer = setInterval(() => void checkCore(), 15_000)
    const sync = setInterval(() => void (document.hidden || syncCore()), 3000)
    // A file dropped outside a drop target must not replace the application.
    const block = (e: DragEvent) => e.preventDefault()
    window.addEventListener('keydown', onKeyDown)
    window.addEventListener('dragover', block)
    window.addEventListener('drop', block)
    return () => {
      clearInterval(timer)
      clearInterval(sync)
      window.removeEventListener('keydown', onKeyDown)
      window.removeEventListener('dragover', block)
      window.removeEventListener('drop', block)
    }
  }, [])

  return (
    <TipProvider>
      <div className="flex h-full flex-col">
        <h1 className="sr-only">PKV AI Studio</h1>
        <Toolbar />
        <main className="flex min-h-0 flex-1">
          <div className="flex min-w-0 flex-1 flex-col">
            <div className="flex min-h-0 flex-1">
              <div className="min-w-0 shrink" style={{ width: left }}><Guard name="library"><Library /></Guard></div>
              <Resizer label="Resize library" axis="x" size={left} min={230} max={560} onResize={(n) => resize('left', n)} />
              <div className="flex min-w-[380px] flex-1"><Guard name="preview"><Preview /></Guard></div>
              <Resizer label="Resize inspector" axis="x" size={right} min={250} max={460} invert onResize={(n) => resize('right', n)} />
              <div className="min-w-0 shrink" style={{ width: right }}><Guard name="inspector"><Inspector /></Guard></div>
            </div>
            <Resizer label="Resize timeline" axis="y" size={timeline} min={150} max={560} invert onResize={(n) => resize('timeline', n)} />
            <div className="flex min-h-[130px] shrink" style={{ height: timeline }}><Guard name="timeline"><Timeline /></Guard></div>
            {terminalOpen && (
              <>
                <Resizer label="Resize developer panel" axis="y" size={terminal} min={110} max={460} invert onResize={(n) => resize('terminal', n)} />
                <div className="min-h-[90px] shrink" style={{ height: terminal }}><Guard name="developer panel"><Suspense><Terminal /></Suspense></Guard></div>
              </>
            )}
          </div>
          {assistantOpen && (
            <>
              <Resizer label="Resize assistant" axis="x" size={assistant} min={260} max={480} invert onResize={(n) => resize('assistant', n)} />
              <div className="min-w-0 shrink" style={{ width: assistant }}><Guard name="assistant"><Suspense><Assistant /></Suspense></Guard></div>
            </>
          )}
        </main>
        {dialog && <Guard key={dialog} name="dialog"><Suspense><Dialogs name={dialog} /></Suspense></Guard>}
        <Toast />
      </div>
    </TipProvider>
  )
}

/** Keeps one failing panel from taking the rest of the editor down. */
class Guard extends Component<{ name: string; children: ReactNode }, { error?: Error }> {
  state: { error?: Error } = {}
  static getDerivedStateFromError = (error: Error) => ({ error })
  componentDidCatch(error: Error) {
    useEditor.getState().addLog(`The ${this.props.name} stopped: ${error.message}`, 'error')
  }
  render() {
    if (!this.state.error) return this.props.children
    return (
      <div role="alert" className="flex h-full flex-1 flex-col items-center justify-center gap-2 bg-panel p-4 text-center">
        <p>The {this.props.name} stopped working. Your project is kept.</p>
        <p className="selectable text-[11px] text-dim">{this.state.error.message}</p>
        <Button variant="outline" onClick={() => this.setState({ error: undefined })}>Reload this panel</Button>
      </div>
    )
  }
}

function Toast() {
  const toast = useEditor((s) => s.toast)
  useEffect(() => {
    if (!toast) return
    const timer = setTimeout(() => useEditor.setState({ toast: undefined }), toast.error ? 6000 : 3500)
    return () => clearTimeout(timer)
  }, [toast])
  return (
    <div role="status" aria-live="polite" className="pointer-events-none fixed bottom-5 left-1/2 z-50 -translate-x-1/2">
      {toast && <div className={cn('max-w-lg rounded-md border border-line bg-raised px-3.5 py-2 shadow-xl', toast.error && 'border-danger/60')}>{toast.text}</div>}
    </div>
  )
}
