import { Cpu, FileUp, Moon, Redo2, Share, Sparkles, SquareTerminal, Sun, Undo2 } from 'lucide-react'
import { Button, cn, IconButton, Menu, Select, Tip, type MenuEntry } from '@/components/ui'
import { copySelected, deleteSelected, duplicateSelected, paste, pickFiles, splitAtPlayhead } from '@/state/commands'
import { useEditor } from '@/state/editor'
import { customize, openDialog, useUi, type Profile } from '@/state/ui'
import { toggleFullscreen } from '@/preview/Preview'

export function Toolbar() {
  const name = useEditor((s) => s.project.name)
  const source = useEditor((s) => s.source)
  const saving = useEditor((s) => s.saving)
  const core = useEditor((s) => s.core)
  const canUndo = useEditor((s) => s.source.kind === 'core' || s.past.length > 0)
  const canRedo = useEditor((s) => s.source.kind === 'core' || s.future.length > 0)
  const quickSync = useEditor((s) => s.hardware?.encoders.some((e) => e.name.endsWith('_qsv') && e.verified))
  const checked = useEditor((s) => !!s.hardware)
  const { theme, profile, assistantOpen, terminalOpen, safeAreas } = useUi()
  const { undo, redo } = useEditor.getState()

  const menus: [string, MenuEntry[]][] = [
    ['File', [
      { label: 'New project…', onSelect: () => openDialog('new-project') },
      { label: 'Open recent…', onSelect: () => openDialog('welcome') },
      { label: 'Template library…', onSelect: () => openDialog('templates') },
      '-',
      { label: 'Save as project file…', disabled: source.kind === 'core' || core !== 'online', onSelect: () => openDialog('save') },
      { label: 'Import media…', shortcut: 'Ctrl+I', onSelect: () => void pickFiles() },
      { label: 'Project settings…', onSelect: () => openDialog('project-settings') },
      '-',
      { label: 'Export…', shortcut: 'Ctrl+E', onSelect: () => openDialog('export') },
      { label: 'Render queue…', onSelect: () => openDialog('queue') },
    ]],
    ['Edit', [
      { label: 'Undo', shortcut: 'Ctrl+Z', disabled: !canUndo, onSelect: () => void undo() },
      { label: 'Redo', shortcut: 'Ctrl+Y', disabled: !canRedo, onSelect: () => void redo() },
      '-',
      { label: 'Copy', shortcut: 'Ctrl+C', onSelect: copySelected },
      { label: 'Paste', shortcut: 'Ctrl+V', onSelect: () => void paste() },
      { label: 'Duplicate', shortcut: 'Ctrl+D', onSelect: () => void duplicateSelected() },
      { label: 'Split', shortcut: 'S', onSelect: splitAtPlayhead },
      { label: 'Delete', shortcut: 'Del', onSelect: () => deleteSelected() },
      '-',
      { label: 'Preferences…', onSelect: () => openDialog('preferences') },
    ]],
    ['View', [
      { label: 'AI assistant', shortcut: 'Ctrl+K', checked: assistantOpen, onSelect: () => useUi.setState({ assistantOpen: !assistantOpen }) },
      { label: 'Developer panel', shortcut: 'Ctrl+`', checked: terminalOpen, onSelect: () => useUi.setState({ terminalOpen: !terminalOpen }) },
      { label: 'Safe areas', shortcut: 'G', checked: safeAreas, onSelect: () => useUi.setState({ safeAreas: !safeAreas }) },
      '-',
      { label: 'Light theme', checked: theme === 'light', onSelect: () => useUi.setState({ theme: theme === 'light' ? 'dark' : 'light' }) },
      { label: 'Fullscreen preview', shortcut: 'F', onSelect: () => void toggleFullscreen() },
    ]],
    ['Tools', [
      { label: 'Hardware and performance…', onSelect: () => openDialog('performance') },
      { label: 'AI providers…', onSelect: () => openDialog('ai-providers') },
      { label: 'MCP configuration…', onSelect: () => openDialog('mcp') },
    ]],
    ['Help', [
      { label: 'Keyboard shortcuts', onSelect: () => openDialog('shortcuts') },
      { label: 'Welcome screen', onSelect: () => openDialog('welcome') },
      { label: 'About', onSelect: () => openDialog('about') },
    ]],
  ]

  const status = source.kind === 'core' ? (saving ? 'Saving' : core === 'online' ? 'Saved by core' : 'Core offline') : 'Demo, kept in this browser'
  return (
    <header className="flex h-11 shrink-0 items-center gap-1 overflow-hidden border-b border-line bg-panel px-2">
      <img src="/icon.svg" alt="" className="size-6" />
      <span className="mr-1 pl-1 text-[13px] font-semibold whitespace-nowrap max-lg:sr-only">PKV AI Studio</span>
      <nav aria-label="Application menu" className="flex">
        {menus.map(([label, items]) => <Menu key={label} trigger={<Button className="px-2 data-[state=open]:bg-hover">{label}</Button>} items={items} />)}
      </nav>
      <div className="mx-1 h-4 w-px bg-line" />
      <IconButton label="Undo" shortcut="Ctrl+Z" disabled={!canUndo} onClick={() => void undo()}><Undo2 /></IconButton>
      <IconButton label="Redo" shortcut="Ctrl+Y" disabled={!canRedo} onClick={() => void redo()}><Redo2 /></IconButton>
      <div className="flex min-w-0 flex-1 items-center justify-center gap-2 px-2">
        <span className="truncate font-medium">{name}</span>
        <span className={cn('truncate text-[11px] text-dim', status === 'Core offline' && 'text-danger')}>{status}</span>
      </div>
      <Tip label={quickSync ? 'Intel Quick Sync encoding was verified with the FFmpeg executable. The native engine does not use it yet.' : checked ? 'No Quick Sync encoder passed its test' : core === 'online' ? 'Testing hardware encoders' : 'Start pkv-server to verify this computer’s hardware'}>
        <Button onClick={() => openDialog('performance')} className={cn('max-xl:px-1.5', quickSync && 'text-teal hover:text-teal')}>
          <Cpu /><span className="max-xl:sr-only">{quickSync ? 'Quick Sync verified' : checked ? 'CPU only' : 'Hardware unverified'}</span>
        </Button>
      </Tip>
      <Select label="Performance profile" className="w-36" value={profile} onChange={(v) => (v === 'custom' ? customize({}) : useUi.setState({ profile: v as Profile }))}
        options={[['low', 'Low hardware'], ['balanced', 'Balanced'], ['high', 'High performance'], ['custom', 'Custom']].map(([value, label]) => ({ value, label }))} />
      <IconButton label={theme === 'dark' ? 'Use light theme' : 'Use dark theme'} onClick={() => useUi.setState({ theme: theme === 'dark' ? 'light' : 'dark' })}>{theme === 'dark' ? <Sun /> : <Moon />}</IconButton>
      <IconButton label="Developer panel" shortcut="Ctrl+`" active={terminalOpen} onClick={() => useUi.setState({ terminalOpen: !terminalOpen })}><SquareTerminal /></IconButton>
      <IconButton label="AI assistant" shortcut="Ctrl+K" active={assistantOpen} onClick={() => useUi.setState({ assistantOpen: !assistantOpen })}><Sparkles /></IconButton>
      <Button variant="outline" className="ml-1" onClick={() => void pickFiles()}><FileUp />Import</Button>
      <Button variant="solid" onClick={() => openDialog('export')}><Share />Export</Button>
    </header>
  )
}
