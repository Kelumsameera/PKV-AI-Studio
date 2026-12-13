import {
  AudioLines, Blend, Captions, Clapperboard, FileDown, FileUp, Film, Folder, Image, LayoutTemplate, Palette, Plus, Search, Shapes, Star, Sticker, Trash2, Type, WandSparkles, X, type LucideIcon,
} from 'lucide-react'
import { memo, useDeferredValue, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { api } from '@/backend/api'
import { Button, cn, ContextMenu, IconButton, Note, TextInput } from '@/components/ui'
import { TEMPLATES } from '@/dev/demo'
import { EFFECTS, FILTERS, LOOKS, MOTION_PRESETS, STICKERS, TEXT_PRESETS, TRANSITIONS, type TextPreset } from '@/model/catalog'
import { endOf, shortTime } from '@/model/time'
import type { Asset } from '@/model/types'
import { addAsset, addCaption, addText, applyFilter, applyLook, applyMyLook, applyTransition, importCaptions, saveMyLook, pickFiles, toggleEffect } from '@/state/commands'
import { draggable } from '@/state/drag'
import { useEditor } from '@/state/editor'
import { transport } from '@/state/transport'
import { openDialog, toggleFavorite, useUi, type LibraryTab, type UserLook } from '@/state/ui'
import { onMediaCache, thumbnails } from '@/timeline/mediaCache'
import { useTemplate } from '@/dialogs/templates'

const TABS: { id: LibraryTab; label: string; icon: LucideIcon }[] = [
  { id: 'media', label: 'Media', icon: Film },
  { id: 'audio', label: 'Audio', icon: AudioLines },
  { id: 'text', label: 'Text', icon: Type },
  { id: 'captions', label: 'Captions', icon: Captions },
  { id: 'effects', label: 'Effects', icon: WandSparkles },
  { id: 'transitions', label: 'Transitions', icon: Blend },
  { id: 'filters', label: 'Filters', icon: Palette },
  { id: 'stickers', label: 'Stickers', icon: Sticker },
  { id: 'motion', label: 'Motion', icon: Shapes },
  { id: 'templates', label: 'Templates', icon: LayoutTemplate },
]

export function Library() {
  const tab = useUi((s) => s.library)
  const [search, setSearch] = useState('')
  const query = useDeferredValue(search.trim().toLowerCase())
  const current = TABS.find((t) => t.id === tab)!
  return (
    <section aria-label="Library" className="flex h-full min-h-0 bg-panel">
      <nav aria-label="Library sections" className="flex w-[70px] shrink-0 flex-col overflow-y-auto border-r border-line py-1">
        {TABS.map(({ id, label, icon: Icon }) => (
          <button
            key={id}
            type="button"
            aria-current={tab === id || undefined}
            onClick={() => {
              useUi.setState({ library: id })
              setSearch('')
            }}
            className={cn('flex shrink-0 flex-col items-center gap-0.5 border-l-2 border-transparent py-[7px] text-[10.5px] text-dim hover:text-text', tab === id && 'border-accent bg-raised text-text')}
          >
            <Icon className={cn('size-4', tab === id && 'text-accent')} />
            {label}
          </button>
        ))}
      </nav>
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex h-10 shrink-0 items-center gap-1.5 border-b border-line px-2">
          {tab === 'captions' ? (
            <span className="flex-1 px-1 font-medium">{current.label}</span>
          ) : (
            <label className="relative flex-1">
              <Search className="absolute top-2 left-2 size-3 text-faint" />
              <TextInput className="pl-7" placeholder={`Search ${current.label.toLowerCase()}`} aria-label={`Search ${current.label.toLowerCase()}`} value={search} onChange={(e) => setSearch(e.target.value)} />
            </label>
          )}
          {(tab === 'media' || tab === 'audio') && <IconButton label="Import media" shortcut="Ctrl+I" variant="outline" onClick={() => void pickFiles()}><FileUp /></IconButton>}
        </div>
        <Content tab={tab} query={query} />
      </div>
    </section>
  )
}

function Content({ tab, query }: { tab: LibraryTab; query: string }) {
  const match = <T extends { name: string }>(items: T[]) => items.filter((i) => i.name.toLowerCase().includes(query))
  switch (tab) {
    case 'media':
      return <Media key="media" query={query} audioOnly={false} />
    case 'audio':
      return <Media key="audio" query={query} audioOnly />
    case 'text':
      return <Scroll><TextGrid items={match(TEXT_PRESETS)} /></Scroll>
    case 'motion':
      return <Scroll><TextGrid items={match(MOTION_PRESETS)} /></Scroll>
    case 'captions':
      return <CaptionList />
    case 'effects':
      return <Effects query={query} />
    case 'transitions':
      return (
        <Scroll hint="A transition plays at the start of a clip.">
          <Grouped items={pinned(match(TRANSITIONS), 'transition')} render={(t) => (
            <Tile key={t.group + t.id} fav={`transition:${t.id}`} label={t.name} onClick={() => void applyTransition(t.id)} {...draggable({ type: 'transition', id: t.id })}>
              <Picture name={`transition-${t.id}`} />
            </Tile>
          )} />
        </Scroll>
      )
    case 'filters':
      return (
        <Scroll hint="Filters set ordinary color adjustments, so you can fine-tune them afterwards.">
          <Grouped items={pinned(match(FILTERS).map((f) => ({ ...f, group: 'All filters' })), 'filter')} render={(f) => (
            <Tile key={f.group + f.id} fav={`filter:${f.id}`} label={f.name} onClick={() => void applyFilter(f)} {...draggable({ type: 'filter', item: f })}>
              <Picture name={`filter-${f.id}`} />
            </Tile>
          )} />
        </Scroll>
      )
    case 'stickers':
      return (
        <Scroll>
          <div className="grid grid-cols-[repeat(auto-fill,minmax(52px,1fr))] gap-1.5">
            {STICKERS.map((s) => {
              const preset = sticker(s)
              return (
                <button key={s} type="button" aria-label={`Add sticker ${s}`} onClick={() => void addText(preset)} {...draggable({ type: 'text', preset })}
                  className="aspect-square rounded border border-line bg-raised text-xl hover:border-accent">{s}</button>
              )
            })}
          </div>
        </Scroll>
      )
    case 'templates':
      return <Templates query={query} />
  }
}

const sticker = (s: string): TextPreset => ({
  id: s, name: `Sticker ${s}`,
  text: { content: s, size: 18, weight: 400, color: '#ffffff', align: 'center', letterSpacing: 0, background: false, animation: 'none' },
})
/** Drawn by the render engine with scripts/make-thumbnails.mjs, so it shows the real result. */
const Picture = ({ name }: { name: string }) => <img src={`/looks/${name}.jpg`} alt="" loading="lazy" draggable={false} className="size-full object-cover" />

const Scroll = ({ children, hint }: { children: ReactNode; hint?: string }) => (
  <div className="min-h-0 flex-1 overflow-y-auto p-2">
    {hint && <p className="px-0.5 pb-2 text-[11px] text-dim">{hint}</p>}
    {children}
  </div>
)
const Grid = ({ children }: { children: ReactNode }) => <div className="grid grid-cols-[repeat(auto-fill,minmax(96px,1fr))] gap-2">{children}</div>

function Grouped<T extends { group: string }>({ items, render }: { items: T[]; render: (i: T) => ReactNode }) {
  if (!items.length) return <Empty />
  return [...new Set(items.map((i) => i.group))].map((g) => (
    <div key={g} className="pb-3">
      <h3 className="pb-1.5 text-[11px] text-dim">{g}</h3>
      <Grid>{items.filter((i) => i.group === g).map(render)}</Grid>
    </div>
  ))
}

const Empty = () => <p className="p-4 text-center text-dim">Nothing matches this search.</p>

function Tile({ label, children, active, fav, ...props }: React.ComponentProps<'button'> & { label: string; active?: boolean; fav?: string }) {
  const starred = useUi((s) => !!fav && s.favorites.includes(fav))
  return (
    <div className="group relative min-w-0">
      <button type="button" aria-pressed={active} className="block w-full min-w-0 text-left" {...props}>
        <span className={cn('flex aspect-video items-center justify-center overflow-hidden rounded border border-line bg-raised text-dim group-hover:border-accent', active && 'border-accent text-accent')}>{children}</span>
        <span className={cn('block truncate pt-1 text-[11px]', active && 'text-accent')}>{label}</span>
      </button>
      {fav && (
        <button type="button" aria-label={starred ? `Remove ${label} from favourites` : `Add ${label} to favourites`} aria-pressed={starred} onClick={() => toggleFavorite(fav)}
          className={cn('absolute top-1 right-1 rounded bg-black/55 p-0.5 text-white opacity-0 group-hover:opacity-100 focus-visible:opacity-100', starred && 'text-warn opacity-100')}>
          <Star className={cn('size-3', starred && 'fill-current')} />
        </button>
      )}
    </div>
  )
}

/** Adds Favourites and Recently used groups, in front, for items of one kind. */
function pinned<T extends { id: string; group: string }>(items: T[], kind: string): T[] {
  const { favorites, recent } = useUi.getState()
  const pick = (keys: string[], group: string) => keys.flatMap((k) => (k.startsWith(`${kind}:`) ? items.filter((i) => `${kind}:${i.id}` === k).map((i) => ({ ...i, group })) : []))
  return [...pick(favorites, 'Favourites'), ...pick(recent, 'Recently used'), ...items]
}

function Effects({ query }: { query: string }) {
  useUi((s) => [s.favorites, s.recent])
  const mine = useUi((s) => s.myLooks)
  const [name, setName] = useState('')
  const has = (n: string) => n.toLowerCase().includes(query)
  type Item = { id: string; name: string; group: string; kind: 'look' | 'effect' | 'mine'; look?: (typeof LOOKS)[number]; effect?: (typeof EFFECTS)[number]; my?: UserLook }
  const all: Item[] = [
    ...mine.filter((m) => has(m.name)).map((m) => ({ id: m.id, name: m.name, group: 'My presets', kind: 'mine' as const, my: m })),
    ...LOOKS.filter((l) => has(l.name)).map((l) => ({ id: l.id, name: l.name, group: l.group, kind: 'look' as const, look: l })),
    ...EFFECTS.filter((e) => has(e.name)).map((e) => ({ id: e.id, name: e.name, group: `Single effects: ${e.group.toLowerCase()}`, kind: 'effect' as const, effect: e })),
  ]
  const { favorites, recent } = useUi.getState()
  const front = (keys: string[], group: string) => keys.flatMap((k) => all.filter((i) => `${i.kind}:${i.id}` === k).map((i) => ({ ...i, group })))
  const items = [...front(favorites, 'Favourites'), ...front(recent, 'Recently used'), ...all]
  return (
    <Scroll hint="Click to use on the selected clip, or drag onto a clip. Everything stays editable in the inspector. Star an item to keep it at the top.">
      <form className="flex gap-1.5 pb-3" onSubmit={(e) => { e.preventDefault(); saveMyLook(name); setName('') }}>
        <TextInput aria-label="Preset name" placeholder="Name for the selected clip's look" maxLength={40} value={name} onChange={(e) => setName(e.target.value)} className="min-w-0 flex-1" />
        <Button type="submit" variant="outline">Save preset</Button>
      </form>
      <Grouped items={items} render={(i) => {
        const key = `${i.group}-${i.kind}-${i.id}`
        if (i.kind === 'effect') return <Effect key={key} item={i.effect!} />
        if (i.kind === 'mine') return (
          <div key={key} className="relative">
            <Tile fav={`mine:${i.id}`} label={i.name} onClick={() => void applyMyLook(i.my!)}><span className="px-1 text-center text-[11px]">{i.my!.effects.length} effects, {Object.keys(i.my!.props).length} settings</span></Tile>
            {i.group === 'My presets' && <button type="button" aria-label={`Delete ${i.name}`} onClick={() => useUi.setState((s) => ({ myLooks: s.myLooks.filter((m) => m.id !== i.id) }))} className="absolute top-1 left-1 rounded bg-black/55 p-0.5 text-white"><X className="size-3" /></button>}
          </div>
        )
        return <Tile key={key} fav={`look:${i.id}`} label={i.name} onClick={() => applyLook(i.look!)} {...draggable({ type: 'look', item: i.look! })}><Picture name={`look-${i.id}`} /></Tile>
      }} />
    </Scroll>
  )
}

function Effect({ item }: { item: (typeof EFFECTS)[number] }) {
  const active = useEditor((s) => s.selection.length > 0 && s.project.tracks.some((t) => t.clips.some((c) => c.id === s.selection[0] && c.effects?.includes(item.id))))
  return (
    <Tile fav={`effect:${item.id}`} label={item.name} active={active} onClick={() => void toggleEffect(item.id, item.name)} {...draggable({ type: 'effect', item })}>
      <Picture name={`effect-${item.id}`} />
    </Tile>
  )
}

const TextGrid = ({ items }: { items: TextPreset[] }) =>
  items.length ? (
    <Grid>{items.map((p) => (
      <Tile key={p.id} label={p.name} onClick={() => void addText(p)} {...draggable({ type: 'text', preset: p })}>
        <span className={cn('truncate px-1 text-center text-text', p.text.background && 'rounded bg-black/50 px-1.5 py-0.5 text-white')}
          style={{ fontWeight: p.text.weight, letterSpacing: `${p.text.letterSpacing / 2}em`, fontSize: Math.min(15, 7 + p.text.size * 0.55) }}>{p.text.content.split('\n')[0]}</span>
      </Tile>
    ))}</Grid>
  ) : <Empty />

const ROW = 46
const FOLDER_ALL = 'All'

/** Media is listed in a windowed column, so large libraries stay cheap. */
function Media({ query, audioOnly }: { query: string; audioOnly: boolean }) {
  const assets = useEditor((s) => s.project.assets)
  const [folder, setFolder] = useState(FOLDER_ALL)
  const [chosen, setChosen] = useState<string>()
  const [top, setTop] = useState(0)
  const [height, setHeight] = useState(600)
  const box = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const observer = new ResizeObserver(([e]) => setHeight(e.contentRect.height))
    observer.observe(box.current!)
    return () => observer.disconnect()
  }, [])
  const pool = useMemo(() => assets.filter((a) => (audioOnly ? a.kind === 'audio' : true)), [assets, audioOnly])
  const folders = useMemo(() => [FOLDER_ALL, ...new Set(pool.map((a) => a.folder ?? 'Project'))], [pool])
  const active = folders.includes(folder) ? folder : FOLDER_ALL
  const items = useMemo(
    () => pool.filter((a) => (active === FOLDER_ALL || (a.folder ?? 'Project') === active) && a.name.toLowerCase().includes(query)),
    [pool, active, query],
  )
  const first = Math.max(0, Math.floor(top / ROW) - 3)
  const visible = items.slice(first, first + Math.ceil(height / ROW) + 6)
  return (
    <>
      <div className="flex shrink-0 flex-wrap gap-1 border-b border-line p-1.5">
        {folders.map((f) => (
          <Button key={f} className="h-6 px-2 text-[11px]" active={active === f} onClick={() => setFolder(f)}>{f !== FOLDER_ALL && <Folder />}{f}</Button>
        ))}
      </div>
      <div
        ref={box}
        className="min-h-0 flex-1 overflow-y-auto"
        onScroll={(e) => setTop(e.currentTarget.scrollTop)}
        onDragOver={(e) => e.preventDefault()}
        onDrop={(e) => {
          e.preventDefault()
          if (e.dataTransfer.files.length) void useEditor.getState().importFiles([...e.dataTransfer.files])
        }}
      >
        {items.length === 0 ? (
          <div className="p-6 text-center text-dim">
            <p className="pb-3">{pool.length ? 'Nothing matches this search.' : 'Drop files here or import them to start.'}</p>
            {!pool.length && <Button variant="outline" onClick={() => void pickFiles()}><FileUp />Import media</Button>}
          </div>
        ) : (
          <div className="relative" style={{ height: items.length * ROW }}>
            {visible.map((a, i) => (
              <div key={a.id} className="absolute inset-x-0" style={{ top: (first + i) * ROW, height: ROW }}>
                <AssetRow asset={a} chosen={chosen === a.id} onChoose={setChosen} />
              </div>
            ))}
          </div>
        )}
      </div>
      <p className="shrink-0 border-t border-line px-2 py-1 text-[11px] text-dim">{items.length} {items.length === 1 ? 'item' : 'items'}. Double-click or drag to add.</p>
    </>
  )
}

const AssetRow = memo(({ asset, chosen, onChoose }: { asset: Asset; chosen: boolean; onChoose: (id: string) => void }) => {
  const remove = () => void useEditor.getState().run([{ op: 'media.remove', params: { assetId: asset.id } }], `Remove ${asset.name}`)
  return (
    <ContextMenu items={[{ label: 'Add at playhead', icon: <Plus />, onSelect: () => void addAsset(asset.id) }, { label: 'Remove from project', icon: <Trash2 />, onSelect: remove }]}>
      <div className={cn('group flex h-full items-center pr-1', chosen ? 'bg-hover' : 'hover:bg-raised')}>
        <button
          type="button"
          aria-pressed={chosen}
          className="flex h-full min-w-0 flex-1 items-center gap-2 pl-2 text-left"
          onClick={() => onChoose(asset.id)}
          onDoubleClick={() => void addAsset(asset.id)}
          {...draggable({ type: 'asset', id: asset.id })}
        >
          <Poster asset={asset} />
          <span className="min-w-0 flex-1">
            <span className="block truncate" title={asset.name}>{asset.name}</span>
            <span className={cn('block text-[11px] text-dim', !asset.url && 'text-danger')}>
              {!asset.url ? 'Offline. Import the file again.' : [asset.kind !== 'image' && shortTime(asset.durationUs), asset.width && `${asset.width}×${asset.height}`].filter(Boolean).join('  ')}
            </span>
          </span>
        </button>
        <IconButton size="small" className="opacity-0 group-hover:opacity-100 focus:opacity-100" label={`Add ${asset.name} at the playhead`} onClick={() => void addAsset(asset.id)}><Plus /></IconButton>
      </div>
    </ContextMenu>
  )
})

function Poster({ asset }: { asset: Asset }) {
  const canvas = useRef<HTMLCanvasElement>(null)
  const visual = asset.kind === 'video' || asset.kind === 'image'
  useEffect(() => {
    if (!visual) return
    const paint = () => {
      const frames = thumbnails(asset)?.frames
      const src = frames?.[Math.min(2, frames.length - 1)]
      const c = canvas.current
      if (!src || !c) return
      c.width = 120
      c.height = 68
      const s = Math.max(120 / src.width, 68 / src.height)
      c.getContext('2d')!.drawImage(src, (120 - src.width * s) / 2, (68 - src.height * s) / 2, src.width * s, src.height * s)
    }
    paint()
    return onMediaCache(paint)
  }, [asset, visual])
  const Icon = asset.kind === 'audio' ? AudioLines : asset.kind === 'image' ? Image : Film
  return (
    <span className={cn('relative flex h-[34px] w-[60px] shrink-0 items-center justify-center overflow-hidden rounded bg-bg text-faint', asset.kind === 'audio' && 'text-teal')}>
      <Icon className="size-4" />
      {visual && <canvas ref={canvas} className="absolute inset-0 size-full" width={1} height={1} />}
    </span>
  )
}

function download(url: string, name: string) {
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.click()
}

function CaptionList() {
  const tracks = useEditor((s) => s.project.tracks)
  const selection = useEditor((s) => s.selection)
  const file = useEditor((s) => (s.source.kind === 'core' ? s.source.file : undefined))
  const { run, select } = useEditor.getState()
  const captions = tracks.filter((t) => t.kind === 'caption').flatMap((t) => t.clips).sort((a, b) => a.startUs - b.startUs)
  return (
    <Scroll>
      <div className="grid grid-cols-2 gap-1.5 pb-2">
        <Button variant="outline" onClick={() => void addCaption()}><Plus />Add caption</Button>
        <Button variant="outline" disabled={!file} onClick={importCaptions}><FileUp />Import file</Button>
        {(['srt', 'vtt'] as const).map((format) => (
          <Button key={format} variant="outline" disabled={!file || !captions.length} onClick={() => download(api.captionsUrl(file!, format), `${file!.replace(/\.json$/i, '')}.${format}`)}>
            <FileDown />Save {format.toUpperCase()}
          </Button>
        ))}
      </div>
      <Note>{file ? 'Write captions here, or import them. Speech recognition is not built yet.' : 'Save the project as a file to import or save SRT and VTT subtitles.'}</Note>
      <ol className="space-y-1.5 pt-2">
        {captions.map((c) => (
          <li key={c.id} className={cn('rounded border bg-raised p-1.5', selection.includes(c.id) ? 'border-accent' : 'border-line')}>
            <button type="button" className="font-mono text-[11px] text-accent" onClick={() => { select([c.id]); transport.seek(c.startUs) }}>{shortTime(c.startUs)} to {shortTime(endOf(c))}</button>
            <textarea
              aria-label="Caption text"
              rows={2}
              className="block w-full resize-none bg-transparent outline-none"
              value={c.text?.content ?? ''}
              onFocus={() => select([c.id])}
              onChange={(e) => void run([{ op: 'clip.update', params: { clipId: c.id, text: { ...c.text, content: e.target.value } } }], 'Edit caption', `caption-${c.id}`)}
            />
          </li>
        ))}
      </ol>
    </Scroll>
  )
}

function Templates({ query }: { query: string }) {
  const apply = useTemplate()
  const items = TEMPLATES.filter((t) => t.name.toLowerCase().includes(query))
  return (
    <Scroll hint="Opens as a new demo project.">
      {items.length ? <Grid>{items.map((t) => (
        <Tile key={t.id} label={t.name} onClick={() => apply(t)}>
          <video src={`/demo/${t.poster}.mp4#t=3`} preload="metadata" muted className="size-full object-cover" />
        </Tile>
      ))}</Grid> : <Empty />}
      <Button variant="outline" className="mt-3 w-full" onClick={() => openDialog('templates')}><Clapperboard />Open template library</Button>
    </Scroll>
  )
}

