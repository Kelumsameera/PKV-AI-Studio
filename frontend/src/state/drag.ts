// Drag and drop from the library to the timeline.
import type { DragEvent } from 'react'
import { EFFECTS, FILTERS, type Look, type TextPreset } from '@/model/catalog'
import { addAsset, addText, applyFilter, applyLook, applyTransition, toggleEffect } from './commands'
import { useEditor } from './editor'

export type Payload =
  | { type: 'asset'; id: string }
  | { type: 'text'; preset: TextPreset }
  | { type: 'transition'; id: string }
  | { type: 'effect'; item: (typeof EFFECTS)[number] }
  | { type: 'look'; item: Look }
  | { type: 'filter'; item: (typeof FILTERS)[number] }

let current: Payload | undefined

export const draggable = (payload: Payload) => ({
  draggable: true,
  onDragStart: (e: DragEvent) => {
    current = payload
    e.dataTransfer.effectAllowed = 'copy'
    e.dataTransfer.setData('text/plain', payload.type)
  },
  onDragEnd: () => void (current = undefined),
})

export async function dropOnTimeline(atUs: number, trackId?: string, clipId?: string) {
  const payload = current
  current = undefined
  if (!payload) return
  if (payload.type === 'asset') return addAsset(payload.id, atUs, trackId)
  if (payload.type === 'text') return addText(payload.preset, atUs, trackId)
  const { select, notify } = useEditor.getState()
  if (!clipId) return notify('Drop this onto a clip', true)
  select([clipId])
  if (payload.type === 'transition') return applyTransition(payload.id, clipId)
  if (payload.type === 'effect') return toggleEffect(payload.item.id, payload.item.name)
  if (payload.type === 'look') return applyLook(payload.item)
  return applyFilter(payload.item)
}
