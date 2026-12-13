// Everything listed here is rendered by the browser preview compositor.
import type { Clip, FxProp, Keys, Props, RampPoint, TextStyle } from './types'

export const TRANSITIONS = [
  { id: 'dissolve', name: 'Cross dissolve', group: 'Basic' },
  { id: 'fade-black', name: 'Fade through black', group: 'Basic' },
  { id: 'fade-white', name: 'Fade through white', group: 'Basic' },
  { id: 'blur', name: 'Blur', group: 'Basic' },
  { id: 'flash', name: 'White flash', group: 'Light' },
  { id: 'burn', name: 'Film burn', group: 'Light' },
  { id: 'wipe', name: 'Wipe', group: 'Wipe' },
  { id: 'iris', name: 'Iris open', group: 'Wipe' },
  { id: 'shutter', name: 'Shutter', group: 'Wipe' },
  { id: 'slide', name: 'Slide', group: 'Motion' },
  { id: 'push', name: 'Push', group: 'Motion' },
  { id: 'whip', name: 'Whip pan', group: 'Motion' },
  { id: 'zoom', name: 'Zoom in', group: 'Motion' },
  { id: 'zoom-out', name: 'Zoom out', group: 'Motion' },
  { id: 'spin', name: 'Spin', group: 'Motion' },
]

export const EFFECTS = [
  { id: 'blur', name: 'Gaussian blur', group: 'Lens' },
  { id: 'vignette', name: 'Vignette', group: 'Lens' },
  { id: 'sharpen', name: 'Sharpen', group: 'Lens' },
  { id: 'flare', name: 'Lens flare', group: 'Lens' },
  { id: 'glow', name: 'Glow', group: 'Light' },
  { id: 'leak', name: 'Light leak', group: 'Light' },
  { id: 'flicker', name: 'Flicker', group: 'Light' },
  { id: 'grain', name: 'Film grain', group: 'Film' },
  { id: 'letterbox', name: 'Letterbox 2.39:1', group: 'Film' },
  { id: 'mono', name: 'Black and white', group: 'Film' },
  { id: 'sepia', name: 'Sepia', group: 'Film' },
  { id: 'shake', name: 'Camera shake', group: 'Motion' },
  { id: 'handheld', name: 'Handheld camera', group: 'Motion' },
  { id: 'mirror', name: 'Mirror', group: 'Stylize' },
  { id: 'pixelate', name: 'Pixelate', group: 'Stylize' },
  { id: 'rgb', name: 'RGB split', group: 'Stylize' },
]

/** The property holding an effect's strength. Mirror is simply on or off. */
export const effectAmount = (id: string) => (id === 'mirror' ? undefined : (`fx${id[0].toUpperCase()}${id.slice(1)}` as FxProp))

export const RAMPS: { id: string; name: string; points: RampPoint[] }[] = [
  { id: 'fast-slow', name: 'Fast to slow', points: [{ at: 0, speed: 3 }, { at: 0.35, speed: 3 }, { at: 0.6, speed: 0.6 }, { at: 1, speed: 0.6 }] },
  { id: 'slow-fast', name: 'Slow to fast', points: [{ at: 0, speed: 0.6 }, { at: 0.4, speed: 0.6 }, { at: 0.65, speed: 3 }, { at: 1, speed: 3 }] },
  { id: 'hero', name: 'Hero moment', points: [{ at: 0, speed: 3 }, { at: 0.25, speed: 3 }, { at: 0.4, speed: 0.5 }, { at: 0.6, speed: 0.5 }, { at: 0.75, speed: 3 }, { at: 1, speed: 3 }] },
  { id: 'bullet', name: 'Bullet time', points: [{ at: 0, speed: 5 }, { at: 0.3, speed: 5 }, { at: 0.38, speed: 0.3 }, { at: 0.62, speed: 0.3 }, { at: 0.7, speed: 5 }, { at: 1, speed: 5 }] },
  { id: 'accelerate', name: 'Smooth acceleration', points: [{ at: 0, speed: 0.4 }, { at: 1, speed: 2 }] },
  { id: 'decelerate', name: 'Smooth deceleration', points: [{ at: 0, speed: 2 }, { at: 1, speed: 0.4 }] },
  { id: 'pulse', name: 'Pulse', points: [{ at: 0, speed: 2 }, { at: 0.25, speed: 0.6 }, { at: 0.5, speed: 2 }, { at: 0.75, speed: 0.6 }, { at: 1, speed: 2 }] },
]

/** Curves beyond the plain eases, as CSS writes them. */
export const CURVES = [
  { value: 'cubic-bezier(0.16,1,0.3,1)', label: 'Cinematic' },
  { value: 'cubic-bezier(0.83,0,0.17,1)', label: 'Strong' },
  { value: 'cubic-bezier(0.34,1.56,0.64,1)', label: 'Overshoot' },
  { value: 'cubic-bezier(0.36,0,0.66,-0.56)', label: 'Anticipate' },
] as const

export const FILTERS: { id: string; name: string; props: Partial<Props> }[] = [
  { id: 'none', name: 'Original', props: {} },
  { id: 'teal', name: 'Teal and orange', props: { contrast: 18, saturation: 22, temperature: 14, shadows: -14, highlights: 10 } },
  { id: 'golden', name: 'Golden hour', props: { temperature: 42, exposure: 8, saturation: 14, highlights: 12 } },
  { id: 'dawn', name: 'Cool dawn', props: { temperature: -38, contrast: 6, shadows: 12, saturation: -8 } },
  { id: 'faded', name: 'Faded print', props: { contrast: -22, shadows: 34, saturation: -26, temperature: 12 } },
  { id: 'noir', name: 'Noir', props: { saturation: -100, contrast: 38, shadows: -18 } },
  { id: 'vivid', name: 'Vivid travel', props: { saturation: 42, contrast: 14, exposure: 5 } },
  { id: 'bleach', name: 'Bleach bypass', props: { saturation: -46, contrast: 40, highlights: 16 } },
]
export const COLOR_PROPS = ['exposure', 'brightness', 'contrast', 'saturation', 'temperature', 'tint', 'hue', 'highlights', 'shadows', 'whites', 'blacks'] as const

const text = (content: string, more: Partial<TextStyle> = {}): TextStyle => ({
  content, size: 9, weight: 600, color: '#ffffff', align: 'center', letterSpacing: 0, background: false, animation: 'none', ...more,
})

export interface TextPreset {
  id: string
  name: string
  text: TextStyle
  props?: Partial<Props>
  keys?: Keys
}

export const TEXT_PRESETS: TextPreset[] = [
  { id: 'title', name: 'Title', text: text('Your title', { size: 14, weight: 700 }) },
  { id: 'subtitle', name: 'Subtitle', text: text('Your subtitle', { size: 6, weight: 400 }), props: { y: 12 } },
  { id: 'sinhala', name: 'සිංහල මාතෘකාව', text: text('ශ්‍රී ලංකාව', { size: 14, weight: 700 }) },
  { id: 'boxed', name: 'Boxed label', text: text('Label', { size: 5, background: true }), props: { y: 30 } },
  {
    id: 'credits', name: 'End credits', text: text('Directed by\nYour name\n\nMusic\nComposer', { size: 5, weight: 400 }),
    keys: { y: [{ atUs: 0, value: 80 }, { atUs: 4e6, value: -80 }] },
  },
]

export const MOTION_PRESETS: TextPreset[] = [
  { id: 'cinema', name: 'Cinematic title', text: text('CINEMATIC', { size: 13, weight: 300, letterSpacing: 0.35, animation: 'tracking' }) },
  { id: 'rise', name: 'Rising title', text: text('Rising title', { size: 12, weight: 700, animation: 'rise' }) },
  { id: 'type', name: 'Typewriter', text: text('Typed on screen', { size: 7, weight: 500, animation: 'typewriter' }) },
  { id: 'lower', name: 'Lower third', text: text('Name\nRole or place', { size: 5, align: 'left', background: true, animation: 'rise' }), props: { x: -32, y: 32 } },
  {
    id: 'cta', name: 'Call to action', text: text('Book your journey', { size: 7, background: true, animation: 'fade' }),
    keys: { scale: [{ atUs: 0, value: 92 }, { atUs: 1e6, value: 104 }, { atUs: 2e6, value: 100 }] },
  },
]

export const STICKERS = ['→', '★', '♥', '✓', '✦', '☀', '✈', '⚑', '●', '▲', '◆', '✚', '♫', '☂', '❄', '∞']

/** Camera moves write ordinary keyframes, so they stay editable. */
export const ANIMATIONS: { id: string; name: string; keys: (durationUs: number) => Keys }[] = [
  { id: 'push', name: 'Push in', keys: (d) => ({ scale: [{ atUs: 0, value: 100 }, { atUs: d, value: 116 }] }) },
  { id: 'pull', name: 'Pull out', keys: (d) => ({ scale: [{ atUs: 0, value: 116 }, { atUs: d, value: 100 }] }) },
  { id: 'pan', name: 'Pan right', keys: (d) => ({ scale: [{ atUs: 0, value: 114 }], x: [{ atUs: 0, value: 6 }, { atUs: d, value: -6 }] }) },
  { id: 'tilt', name: 'Tilt up', keys: (d) => ({ scale: [{ atUs: 0, value: 114 }], y: [{ atUs: 0, value: -6 }, { atUs: d, value: 6 }] }) },
  {
    id: 'fade', name: 'Fade in and out',
    keys: (d) => ({ opacity: [{ atUs: 0, value: 0 }, { atUs: d * 0.2, value: 100 }, { atUs: d * 0.8, value: 100 }, { atUs: d, value: 0 }] }),
  },
  {
    id: 'settle', name: 'Settle',
    keys: (d) => ({
      rotation: [{ atUs: 0, value: -7 }, { atUs: Math.min(d, 1.2e6), value: 0 }],
      scale: [{ atUs: 0, value: 130 }, { atUs: Math.min(d, 1.2e6), value: 100 }],
    }),
  },
]

export const transitionName = (id: string) => TRANSITIONS.find((t) => t.id === id)?.name ?? id
export const effectName = (id: string) => EFFECTS.find((t) => t.id === id)?.name ?? id

export const presetClip = (preset: TextPreset): Omit<Clip, 'id' | 'startUs'> => ({
  name: preset.name, durationUs: 4e6, sourceStartUs: 0, text: preset.text, props: preset.props, keys: preset.keys,
})
