import { stepFrames, toggleFullscreen } from '@/preview/Preview'
import { addMarker, copySelected, groupSelected, ungroupSelected, deleteSelected, duplicateSelected, paste, pickFiles, splitAtPlayhead, trimToPlayhead } from './commands'
import { useEditor } from './editor'
import { transport } from './transport'
import { openDialog, useUi } from './ui'

const zoom = (factor: number) => useUi.setState((s) => ({ zoom: Math.min(400, Math.max(2, s.zoom * factor)) }))
const toggle = (key: 'snapping' | 'ripple' | 'mixerOpen' | 'safeAreas' | 'terminalOpen' | 'assistantOpen') => useUi.setState((s) => ({ [key]: !s[key] }))

/** Key names are written as shown to the user and matched the same way. */
export const SHORTCUTS: { keys: string; label: string; run: () => void }[] = [
  { keys: 'Space', label: 'Play or pause', run: transport.toggle },
  { keys: 'ArrowLeft', label: 'Previous frame', run: () => stepFrames(-1) },
  { keys: 'ArrowRight', label: 'Next frame', run: () => stepFrames(1) },
  { keys: 'Shift+ArrowLeft', label: 'Back 10 frames', run: () => stepFrames(-10) },
  { keys: 'Shift+ArrowRight', label: 'Forward 10 frames', run: () => stepFrames(10) },
  { keys: 'Home', label: 'Go to start', run: () => transport.seek(0) },
  { keys: 'End', label: 'Go to end', run: () => transport.seek(transport.endUs) },
  { keys: 'S', label: 'Split at playhead', run: splitAtPlayhead },
  { keys: 'Q', label: 'Trim start to playhead', run: () => trimToPlayhead('start') },
  { keys: 'W', label: 'Trim end to playhead', run: () => trimToPlayhead('end') },
  { keys: 'Delete', label: 'Delete clip', run: () => deleteSelected() },
  { keys: 'Shift+Delete', label: 'Ripple delete', run: () => deleteSelected(true) },
  { keys: 'Ctrl+Z', label: 'Undo', run: () => void useEditor.getState().undo() },
  { keys: 'Ctrl+Y', label: 'Redo', run: () => void useEditor.getState().redo() },
  { keys: 'Ctrl+Shift+Z', label: 'Redo (alternative)', run: () => void useEditor.getState().redo() },
  { keys: 'Ctrl+C', label: 'Copy clip', run: copySelected },
  { keys: 'Ctrl+V', label: 'Paste at playhead', run: () => void paste() },
  { keys: 'Ctrl+D', label: 'Duplicate clip', run: () => void duplicateSelected() },
  { keys: 'Ctrl+I', label: 'Import media', run: () => void pickFiles() },
  { keys: 'Ctrl+E', label: 'Export', run: () => openDialog('export') },
  { keys: 'N', label: 'Toggle snapping', run: () => toggle('snapping') },
  { keys: 'R', label: 'Toggle ripple editing', run: () => toggle('ripple') },
  { keys: 'M', label: 'Add marker at playhead', run: addMarker },
  { keys: 'Ctrl+G', label: 'Group clips', run: groupSelected },
  { keys: 'Ctrl+Shift+G', label: 'Ungroup clips', run: ungroupSelected },
  { keys: 'G', label: 'Toggle safe areas', run: () => toggle('safeAreas') },
  { keys: 'F', label: 'Fullscreen preview', run: () => void toggleFullscreen() },
  { keys: '=', label: 'Zoom timeline in', run: () => zoom(1.4) },
  { keys: '-', label: 'Zoom timeline out', run: () => zoom(1 / 1.4) },
  { keys: 'Shift+Z', label: 'Fit timeline', run: () => document.getElementById('timeline-fit')?.click() },
  { keys: 'Ctrl+`', label: 'Developer panel', run: () => toggle('terminalOpen') },
  { keys: 'Ctrl+K', label: 'AI assistant', run: () => toggle('assistantOpen') },
]

const byKeys = new Map(SHORTCUTS.map((s) => [s.keys, s]))

export function onKeyDown(e: KeyboardEvent) {
  if (e.defaultPrevented || useUi.getState().dialog) return
  const target = e.target as HTMLElement
  // Let controls handle their own keys.
  if (target.closest('input, textarea, select, [contenteditable], [role=menu], [role=listbox]')) return
  const plain = !e.ctrlKey && !e.metaKey
  if (target.closest('[role=slider], [role=combobox]') && /^(Arrow|Home|End| |Enter)/.test(e.key)) return
  if (plain && e.key === ' ' && target.closest('button:focus-visible')) return
  if (e.ctrlKey && e.key.toLowerCase() === 'c' && getSelection()?.toString()) return
  const key = e.key === ' ' ? 'Space' : e.key === 'Backspace' ? 'Delete' : e.key.length === 1 ? e.key.toUpperCase() : e.key
  const combo = [!plain && 'Ctrl', e.shiftKey && 'Shift', key].filter(Boolean).join('+')
  const shortcut = byKeys.get(combo)
  if (!shortcut || e.altKey) return
  e.preventDefault()
  shortcut.run()
}
