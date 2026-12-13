// The editor document. It matches the Go project schema, except that the mask shape
// lives in props here; backend/api.ts converts it.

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

export type TrackKind = 'video' | 'audio' | 'text' | 'caption' | 'adjustment'

export interface Track {
  id: string
  kind: TrackKind
  name: string
  muted?: boolean
  hidden?: boolean
  locked?: boolean
  solo?: boolean
  audio?: TrackAudio
  clips: Clip[]
}

/** Sound of a whole track, in dB except where noted. */
export interface TrackAudio {
  gainDb?: number
  lowDb?: number
  midDb?: number
  highDb?: number
  /** 0 to 100. */
  compress?: number
  /** The track that lowers this one while it sounds. */
  duckUnder?: string
  duckDb?: number
}

export interface Marker {
  id: string
  timeUs: number
  label?: string
}

export interface Clip {
  id: string
  /** Clips with the same group are selected and moved together. */
  group?: string
  assetId?: string
  name?: string
  startUs: number
  sourceStartUs: number
  durationUs: number
  speed?: Rational
  /** Relative speeds across the clip; the average stays at speed. */
  ramp?: RampPoint[]
  reverse?: boolean
  /** Holds the frame at sourceStartUs. */
  freeze?: boolean
  props?: Partial<Props>
  keys?: Keys
  effects?: string[]
  transition?: Transition
  text?: TextStyle
}

/** A relative speed at a place from 0 to 1 in a clip. */
export interface RampPoint {
  at: number
  speed: number
}

export interface Transition {
  type: string
  durationUs: number
}

export type MaskShape = 'none' | 'ellipse' | 'rectangle' | 'split'

/** Strength of an adjustable effect, in percent of its normal look. */
export type FxProp =
  | 'fxBlur' | 'fxVignette' | 'fxSharpen' | 'fxFlare' | 'fxGlow' | 'fxLeak' | 'fxFlicker' | 'fxGrain'
  | 'fxLetterbox' | 'fxMono' | 'fxSepia' | 'fxShake' | 'fxHandheld' | 'fxPixelate' | 'fxRgb'

/** Positions are percentages of the frame, so they survive resolution changes. */
export interface Props extends Record<FxProp, number> {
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
  tint: number
  hue: number
  whites: number
  blacks: number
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
  volume: 100, fadeInUs: 0, fadeOutUs: 0, mask: 'none', maskSize: 70, maskFeather: 20, tint: 0, hue: 0, whites: 0, blacks: 0,
  fxBlur: 100, fxVignette: 100, fxSharpen: 100, fxFlare: 100, fxGlow: 100, fxLeak: 100, fxFlicker: 100, fxGrain: 100,
  fxLetterbox: 100, fxMono: 100, fxSepia: 100, fxShake: 100, fxHandheld: 100, fxPixelate: 100, fxRgb: 100,
}

export type NumericProp = Exclude<keyof Props, 'mask'>

/** The range the core accepts for a property; mirrors internal/project/looks.go. */
export function propLimits(prop: NumericProp): [number, number] {
  if (prop.startsWith('fx')) return [0, 300]
  switch (prop) {
    case 'x': case 'y': return [-1000, 1000]
    case 'scale': return [0, 2000]
    case 'rotation': return [-36000, 36000]
    case 'volume': return [0, 400]
    case 'hue': return [-180, 180]
    case 'fadeInUs': case 'fadeOutUs': return [0, Number.MAX_SAFE_INTEGER]
    case 'exposure': case 'brightness': case 'contrast': case 'saturation': case 'temperature': case 'tint':
    case 'whites': case 'blacks': case 'highlights': case 'shadows': return [-100, 100]
    default: return [0, 100]
  }
}

/** Keyframe times are relative to the clip start. */
export interface Keyframe {
  atUs: number
  value: number
  /** Shape of the change to the next keyframe; eases in and out when absent. */
  ease?: 'linear' | 'hold' | 'in' | 'out' | `cubic-bezier(${string})`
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
  markers?: Marker[]
}

/** One editing step; the same shape the CLI, MCP and editing scripts use. */
export interface Operation {
  op: string
  params: Record<string, unknown>
}
