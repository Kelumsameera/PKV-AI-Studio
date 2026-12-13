import { Check, Minus } from 'lucide-react'
import { DEMO_HARDWARE } from '@/dev/demo'
import { useEditor } from '@/state/editor'

/** Verified values come from the Go core; anything else is labelled as expected. */
export function HardwareTable() {
  const hw = useEditor((s) => s.hardware)
  const core = useEditor((s) => s.core)
  const rows: [string, string][] = hw
    ? [
        ['Processor', `${hw.cpu ?? 'Unknown'} (${hw.logicalCpus} threads)`],
        ['Graphics', hw.gpus?.map((g) => `${g.name}${g.driver ? `, driver ${g.driver}` : ''}`).join('; ') ?? 'Unknown'],
        ['Memory', hw.ramBytes ? `${(hw.ramBytes / 2 ** 30).toFixed(1)} GB` : 'Unknown'],
      ]
    : [['Processor', DEMO_HARDWARE.cpu], ['Graphics', DEMO_HARDWARE.gpu], ['Memory', DEMO_HARDWARE.ram], ['Video codec', DEMO_HARDWARE.codec]]
  return (
    <div className="selectable">
      <p className={hw ? 'pb-2 text-teal' : 'pb-2 text-warn'}>
        {hw ? 'Verified on this computer by the PKV core' : core === 'online' ? 'Testing encoders. Showing the expected target hardware meanwhile.' : 'Not verified. This is the expected target hardware; start pkv-server to check this computer.'}
      </p>
      <dl>
        {rows.map(([k, v]) => <div key={k} className="flex gap-3 border-b border-line py-1.5"><dt className="w-24 shrink-0 text-dim">{k}</dt><dd>{v}</dd></div>)}
      </dl>
      {hw && (
        <>
          <h3 className="pt-3 pb-1 text-dim">Hardware encoders, tested with a short encode by the {hw.probedWith}</h3>
          <ul>
            {hw.encoders.map((e) => (
              <li key={e.name} className="flex items-center gap-2 py-1">
                {e.verified ? <Check aria-label="Works" className="size-3.5 text-teal" /> : <Minus aria-label="Unavailable" className="size-3.5 text-faint" />}
                <span className="w-24 font-mono">{e.name}</span><span className="text-dim">{e.vendor}{e.verified ? '' : ', unavailable'}</span>
              </li>
            ))}
          </ul>
        </>
      )}
      <p className="pt-2 text-dim">Exports draw with Direct3D 11 and encode with the first working encoder above. If the graphics chip fails at either, the CPU does it.</p>
    </div>
  )
}
