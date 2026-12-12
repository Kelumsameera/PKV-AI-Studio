// Shared controls, following the shadcn/ui pattern: Radix behaviour, local styling.
import { cva, type VariantProps } from 'class-variance-authority'
import { clsx, type ClassValue } from 'clsx'
import { Check, ChevronDown, X } from 'lucide-react'
import { ContextMenu as RContext, Dialog as RDialog, DropdownMenu as RMenu, Select as RSelect, Slider as RSlider, Switch as RSwitch, Tooltip as RTooltip } from 'radix-ui'
import { useEffect, useRef, useState, type ComponentProps, type ReactNode } from 'react'
import { twMerge } from 'tailwind-merge'

export const cn = (...v: ClassValue[]) => twMerge(clsx(v))

const button = cva(
  'inline-flex shrink-0 items-center justify-center gap-1.5 rounded-[5px] whitespace-nowrap transition-colors disabled:opacity-40 [&_svg]:shrink-0',
  {
    variants: {
      variant: {
        ghost: 'text-dim hover:bg-hover hover:text-text',
        solid: 'bg-accent-strong font-medium text-white hover:brightness-110',
        outline: 'border border-line bg-raised text-text hover:bg-hover',
      },
      size: { icon: 'size-7 [&_svg]:size-4', small: 'size-6 [&_svg]:size-3.5', text: 'h-7 px-2.5 [&_svg]:size-3.5' },
      active: { true: 'bg-hover text-accent hover:text-accent', false: '' },
    },
    defaultVariants: { variant: 'ghost', size: 'text', active: false },
  },
)

type ButtonProps = ComponentProps<'button'> & VariantProps<typeof button>

export const Button = ({ className, variant, size, active, ...props }: ButtonProps) => (
  <button type="button" className={cn(button({ variant, size, active }), className)} {...props} />
)

/** An icon button whose label doubles as its tooltip. */
export function IconButton({ label, shortcut, children, size = 'icon', active, ...props }: ButtonProps & { label: string; shortcut?: string }) {
  return (
    <Tip label={label} shortcut={shortcut}>
      <Button size={size} active={active} aria-label={label} aria-pressed={active ?? undefined} {...props}>
        {children}
      </Button>
    </Tip>
  )
}

export const TipProvider = ({ children }: { children: ReactNode }) => <RTooltip.Provider delayDuration={450}>{children}</RTooltip.Provider>

export function Tip({ label, shortcut, children }: { label: ReactNode; shortcut?: string; children: ReactNode }) {
  return (
    <RTooltip.Root>
      <RTooltip.Trigger asChild>{children}</RTooltip.Trigger>
      <RTooltip.Portal>
        <RTooltip.Content sideOffset={6} collisionPadding={6} className="z-60 max-w-64 rounded border border-line bg-raised px-2 py-1 text-[11px] text-text shadow-lg">
          {label}
          {shortcut && <span className="ml-2 font-mono text-dim">{shortcut}</span>}
        </RTooltip.Content>
      </RTooltip.Portal>
    </RTooltip.Root>
  )
}

const menuBox = 'z-50 min-w-48 rounded-md border border-line bg-raised p-1 text-text shadow-xl'
const menuItem =
  'flex h-7 items-center gap-2 rounded px-2 outline-none data-[disabled]:opacity-40 data-[highlighted]:bg-accent-strong data-[highlighted]:text-white [&_svg]:size-3.5'

export type MenuEntry = { label: string; shortcut?: string; icon?: ReactNode; onSelect: () => void; disabled?: boolean; checked?: boolean } | '-'

const entries = (items: MenuEntry[], Item: typeof RMenu.Item, Separator: typeof RMenu.Separator) =>
  items.map((i, n) =>
    i === '-' ? (
      <Separator key={n} className="my-1 h-px bg-line" />
    ) : (
      <Item key={n} className={menuItem} disabled={i.disabled} onSelect={i.onSelect}>
        {i.checked !== undefined ? <Check className={cn(!i.checked && 'invisible')} /> : i.icon}
        <span className="flex-1">{i.label}</span>
        {i.shortcut && <span className="pl-6 font-mono text-[11px] opacity-70">{i.shortcut}</span>}
      </Item>
    ),
  )

export const Menu = ({ trigger, items, align = 'start' }: { trigger: ReactNode; items: MenuEntry[]; align?: 'start' | 'end' }) => (
  <RMenu.Root modal={false}>
    <RMenu.Trigger asChild>{trigger}</RMenu.Trigger>
    <RMenu.Portal>
      <RMenu.Content className={menuBox} align={align} sideOffset={4} collisionPadding={6}>
        {entries(items, RMenu.Item, RMenu.Separator)}
      </RMenu.Content>
    </RMenu.Portal>
  </RMenu.Root>
)

export const ContextMenu = ({ children, items }: { children: ReactNode; items: MenuEntry[] }) => (
  <RContext.Root modal={false}>
    <RContext.Trigger asChild>{children}</RContext.Trigger>
    <RContext.Portal>
      <RContext.Content className={menuBox} collisionPadding={6}>
        {entries(items, RContext.Item, RContext.Separator)}
      </RContext.Content>
    </RContext.Portal>
  </RContext.Root>
)

interface SelectProps {
  label: string
  value: string
  options: { value: string; label: string; disabled?: boolean }[]
  onChange: (v: string) => void
  className?: string
}

export const Select = ({ label, value, options, onChange, className }: SelectProps) => (
  <RSelect.Root value={value} onValueChange={onChange}>
    <RSelect.Trigger aria-label={label} className={cn('flex h-7 items-center justify-between gap-1 rounded-[5px] border border-line bg-raised px-2 hover:bg-hover', className)}>
      <span className="truncate">
        <RSelect.Value />
      </span>
      <ChevronDown className="size-3 shrink-0 text-dim" />
    </RSelect.Trigger>
    <RSelect.Portal>
      <RSelect.Content position="popper" sideOffset={4} collisionPadding={6} className={cn(menuBox, 'max-h-72 min-w-(--radix-select-trigger-width)')}>
        <RSelect.Viewport>
          {options.map((o) => (
            <RSelect.Item key={o.value} value={o.value} disabled={o.disabled} className={menuItem}>
              <RSelect.ItemText>{o.label}</RSelect.ItemText>
            </RSelect.Item>
          ))}
        </RSelect.Viewport>
      </RSelect.Content>
    </RSelect.Portal>
  </RSelect.Root>
)

export const Switch = ({ label, checked, onChange, disabled }: { label: string; checked: boolean; onChange: (v: boolean) => void; disabled?: boolean }) => (
  <RSwitch.Root
    aria-label={label}
    checked={checked}
    disabled={disabled}
    onCheckedChange={onChange}
    className="h-4 w-7 shrink-0 rounded-full border border-line bg-bg transition-colors disabled:opacity-40 data-[state=checked]:bg-accent-strong"
  >
    <RSwitch.Thumb className="block size-3 translate-x-px rounded-full bg-text transition-transform data-[state=checked]:translate-x-[13px] data-[state=checked]:bg-white" />
  </RSwitch.Root>
)

interface SliderProps {
  label: string
  value: number
  min: number
  max: number
  step?: number
  onChange: (v: number) => void
  className?: string
}

export const Slider = ({ label, value, min, max, step = 1, onChange, className }: SliderProps) => (
  <RSlider.Root
    className={cn('relative flex h-5 flex-1 touch-none items-center', className)}
    value={[Math.min(max, Math.max(min, value))]}
    min={min}
    max={max}
    step={step}
    onValueChange={([v]) => onChange(v)}
  >
    <RSlider.Track className="relative h-[3px] grow rounded-full bg-hover">
      <RSlider.Range className="absolute h-full rounded-full bg-accent" />
    </RSlider.Track>
    <RSlider.Thumb aria-label={label} className="block size-3 rounded-full border-2 border-accent bg-panel" />
  </RSlider.Root>
)

/** A numeric field that commits on Enter or blur and restores invalid input. */
export function NumberInput({ label, value, min, max, unit, onChange, className }: Omit<SliderProps, 'step'> & { unit?: string }) {
  const shown = String(Math.round(value * 100) / 100)
  const [draft, setDraft] = useState(shown)
  const skip = useRef(false)
  useEffect(() => setDraft(shown), [shown])
  const commit = () => {
    const n = Number(draft)
    if (skip.current || draft.trim() === '' || !Number.isFinite(n)) setDraft(shown)
    else if (draft !== shown) {
      const next = Math.min(max, Math.max(min, n))
      setDraft(String(next))
      onChange(next)
    }
    skip.current = false
  }
  return (
    <label className={cn('flex h-6 w-16 shrink-0 items-center rounded border border-line bg-bg px-1.5 focus-within:border-accent', className)}>
      <input
        aria-label={label}
        inputMode="decimal"
        className="w-full min-w-0 bg-transparent text-right tabular-nums outline-none"
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={commit}
        onFocus={(e) => e.target.select()}
        onKeyDown={(e) => {
          if (e.key === 'Escape') skip.current = true
          if (e.key === 'Enter' || e.key === 'Escape') e.currentTarget.blur()
        }}
      />
      {unit && <span className="pl-0.5 text-faint">{unit}</span>}
    </label>
  )
}

export const TextInput = ({ className, ...props }: ComponentProps<'input'>) => (
  <input className={cn('h-7 w-full rounded-[5px] border border-line bg-bg px-2 outline-none placeholder:text-faint focus:border-accent', className)} {...props} />
)

/** A labelled row in a settings form. */
export const Field = ({ label, hint, children }: { label: string; hint?: ReactNode; children: ReactNode }) => (
  <div className="flex min-h-9 items-center justify-between gap-4 py-1">
    <div>
      <div>{label}</div>
      {hint && <div className="text-[11px] text-dim">{hint}</div>}
    </div>
    <div className="flex shrink-0 items-center gap-2">{children}</div>
  </div>
)

export const Note = ({ children, tone = 'info' }: { children: ReactNode; tone?: 'info' | 'warn' }) => (
  <p className={cn('rounded border px-2.5 py-2 leading-relaxed text-dim', tone === 'warn' ? 'border-warn/40 bg-warn/8' : 'border-line bg-bg/40')}>{children}</p>
)

export function Modal({ title, children, footer, onClose, wide }: { title: string; children: ReactNode; footer?: ReactNode; onClose: () => void; wide?: boolean }) {
  return (
    <RDialog.Root open onOpenChange={(open) => !open && onClose()}>
      <RDialog.Portal>
        <RDialog.Overlay className="fixed inset-0 z-40 bg-black/55" />
        <RDialog.Content
          aria-describedby={undefined}
          className={cn('fixed top-1/2 left-1/2 z-40 flex max-h-[86vh] w-[94vw] -translate-x-1/2 -translate-y-1/2 flex-col rounded-lg border border-line bg-panel shadow-2xl outline-none', wide ? 'max-w-3xl' : 'max-w-lg')}
        >
          <div className="flex h-11 shrink-0 items-center justify-between border-b border-line pr-2 pl-4">
            <RDialog.Title className="text-[13px] font-semibold">{title}</RDialog.Title>
            <RDialog.Close asChild>
              <Button size="icon" aria-label="Close">
                <X />
              </Button>
            </RDialog.Close>
          </div>
          <div className="min-h-0 flex-1 overflow-y-auto p-4">{children}</div>
          {footer && <div className="flex shrink-0 items-center justify-end gap-2 border-t border-line px-4 py-3">{footer}</div>}
        </RDialog.Content>
      </RDialog.Portal>
    </RDialog.Root>
  )
}

/** A drag handle that resizes a panel; also works with the arrow keys. */
export function Resizer({ label, axis, size, min, max, invert, onResize }: {
  label: string; axis: 'x' | 'y'; size: number; min: number; max: number; invert?: boolean; onResize: (n: number) => void
}) {
  const start = useRef<{ at: number; size: number }>(null)
  const apply = (n: number) => onResize(Math.round(Math.min(max, Math.max(min, n))))
  const sign = invert ? -1 : 1
  const at = (e: React.PointerEvent) => (axis === 'x' ? e.clientX : e.clientY)
  return (
    <div
      role="separator"
      tabIndex={0}
      aria-label={label}
      aria-orientation={axis === 'x' ? 'vertical' : 'horizontal'}
      aria-valuenow={size}
      aria-valuemin={min}
      aria-valuemax={max}
      className={cn('z-10 shrink-0 bg-bg transition-colors hover:bg-accent/60 active:bg-accent', axis === 'x' ? 'w-1 cursor-col-resize' : 'h-1 cursor-row-resize')}
      onPointerDown={(e) => {
        e.currentTarget.setPointerCapture(e.pointerId)
        start.current = { at: at(e), size }
      }}
      onPointerMove={(e) => start.current && apply(start.current.size + (at(e) - start.current.at) * sign)}
      onLostPointerCapture={() => void (start.current = null)}
      onKeyDown={(e) => {
        const step = { ArrowLeft: -16, ArrowUp: -16, ArrowRight: 16, ArrowDown: 16 }[e.key]
        if (!step) return
        e.preventDefault()
        e.stopPropagation()
        apply(size + step * sign)
      }}
    />
  )
}
