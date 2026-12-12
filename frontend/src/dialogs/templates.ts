import type { TEMPLATES } from '@/dev/demo'
import { useEditor } from '@/state/editor'
import { useUi } from '@/state/ui'

/** Opens a template. From another demo project this can be undone. */
export const useTemplate = () => (t: (typeof TEMPLATES)[number]) => {
  const { open, notify, source } = useEditor.getState()
  open(t.build(), { kind: 'demo' })
  useUi.setState({ dialog: undefined })
  notify(source.kind === 'demo' ? `Opened ${t.name}. Undo returns to your previous project.` : `Opened ${t.name} as a demo project`)
}
