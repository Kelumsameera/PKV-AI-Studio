// The editor document. Field names match the Go project schema wherever the core
// already supports them; everything else is marked as preview-only.

export interface Rational {
  num: number
  den: number
}

export interface Settings {
  width: number
  height: number
  fps: Rational
  sampleRate: number
}

export type AssetKind = 'video' | 'audio' | 'image' | 'offline'

export interface Asset {
  id: string
  kind: AssetKind
  name: string
  url?: string
  durationUs: number
  width?: number
  height?: number
  hasAudio?: boolean
  folder?: string
}

/** Text, caption and adjustment tracks exist only in the preview for now. */
export type TrackKind = 'video' | 'audio' | 'text' | 'caption' | 'adjustment'

export interface Track {
  id: string
  kind: TrackKind
  name: string
  muted?: boolean
  hidden?: boolean
  locked?: boolean
  solo?: boolean
  clips: Clip[]
}

export interface Clip {
  id: string
  assetId?: string
  name?: string
  startUs: number
  sourceStartUs: number
  durationUs: number
  speed?: Rational
  // Preview-only fields, not stored by the core yet.
  props?: Partial<Props>
  keys?: Keys
  effects?: string[]
  transition?: Transition
  text?: TextStyle
}

export interface Transition {
  type: string
  durationUs: number
}

export type MaskShape = 'none' | 'ellipse' | 'rectangle' | 'split'

/** Positions are percentages of the frame, so they survive resolution changes. */
export interface Props {
  x: number
  y: number
  scale: number
  rotation: number
  opacity: number
  anchorX: number
  anchorY: number
  cropL: number
  cropT: number
  cropR: number
  cropB: number
  exposure: number
  brightness: number
  contrast: number
  saturation: number
  temperature: number
  highlights: number
  shadows: number
  volume: number
  fadeInUs: number
  fadeOutUs: number
  mask: MaskShape
  maskSize: number
  maskFeather: number
}

export const defaults: Props = {
  x: 0, y: 0, scale: 100, rotation: 0, opacity: 100, anchorX: 50, anchorY: 50,
  cropL: 0, cropT: 0, cropR: 0, cropB: 0,
  exposure: 0, brightness: 0, contrast: 0, saturation: 0, temperature: 0, highlights: 0, shadows: 0,
  volume: 100, fadeInUs: 0, fadeOutUs: 0, mask: 'none', maskSize: 70, maskFeather: 20,
}

export type NumericProp = Exclude<keyof Props, 'mask'>

/** Keyframe times are relative to the clip start. */
export interface Keyframe {
  atUs: number
  value: number
}
export type Keys = Partial<Record<NumericProp, Keyframe[]>>

export interface TextStyle {
  content: string
  size: number // percent of frame height
  weight: number
  color: string
  align: 'left' | 'center' | 'right'
  letterSpacing: number // em
  background: boolean
  animation: 'none' | 'fade' | 'rise' | 'typewriter' | 'tracking'
}

export interface Project {
  name: string
  revision: number
  settings: Settings
  assets: Asset[]
  tracks: Track[] // bottom to top, as in the core
}

/** One editing step; the same shape the CLI, MCP and editing scripts use. */
export interface Operation {
  op: string
  params: Record<string, unknown>
}
