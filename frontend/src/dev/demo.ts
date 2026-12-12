// Development adapter: an in-browser demonstration project. Its media is synthetic
// (scripts/make-demo-assets.py). Nothing here is sent to or produced by the core.
import { FILTERS, MOTION_PRESETS } from '@/model/catalog'
import type { Asset, Clip, Project, Settings, TextStyle, Track } from '@/model/types'

const S = 1e6
const NARRATION_SECONDS = 14.98 // measured with ffprobe

const video = (id: string, name: string): Asset => ({
  id, kind: 'video', name, url: `/demo/${id}.mp4`, durationUs: 8 * S, width: 640, height: 360, folder: 'Footage',
})
const audio = (id: string, name: string, seconds: number, folder: string): Asset => ({
  id, kind: 'audio', name, url: `/demo/${id}.m4a`, durationUs: Math.floor(seconds * S), hasAudio: true, folder,
})

const ASSETS: Asset[] = [
  video('ocean-sunrise', 'Ocean sunrise.mp4'),
  video('misty-peaks', 'Misty peaks.mp4'),
  video('tea-hills', 'Tea hills.mp4'),
  video('star-lagoon', 'Star lagoon.mp4'),
  video('above-clouds', 'Above the clouds.mp4'),
  audio('music', 'Journey theme.m4a', 40, 'Music'),
  audio('narration', 'Narration.m4a', NARRATION_SECONDS, 'Voice'),
  audio('whoosh', 'Whoosh.m4a', 1.1, 'Sound effects'),
  audio('impact', 'Cinematic impact.m4a', 2, 'Sound effects'),
]

const hd: Settings = { width: 1920, height: 1080, fps: { num: 30, den: 1 }, sampleRate: 48000 }
const vertical: Settings = { ...hd, width: 1080, height: 1920 }

const clip = (id: string, assetId: string, start: number, duration: number, more: Partial<Clip> = {}): Clip => ({
  id, assetId, name: ASSETS.find((a) => a.id === assetId)?.name, startUs: start * S, durationUs: duration * S, sourceStartUs: 0, ...more,
})
const title = (id: string, start: number, duration: number, content: string, style: Partial<TextStyle>, more: Partial<Clip> = {}): Clip => ({
  id, name: content.split('\n')[0], startUs: start * S, durationUs: duration * S, sourceStartUs: 0,
  text: { ...MOTION_PRESETS[0].text, content, ...style }, ...more,
})
const plain: Partial<TextStyle> = { weight: 600, letterSpacing: 0 }
const track = (id: string, kind: Track['kind'], name: string, clips: Clip[]): Track => ({ id, kind, name, clips })
const caption = (i: number, start: number, duration: number, content: string) =>
  title(`cap-${i}`, start, duration, content, { size: 4.6, weight: 500, letterSpacing: 0, animation: 'none', background: true }, { props: { y: 39 } })
const push = (seconds: number) => ({ scale: [{ atUs: 0, value: 100 }, { atUs: seconds * S, value: 114 }] })

export const demoProject = (): Project => ({
  name: 'Island Journey',
  revision: 0,
  settings: hd,
  assets: ASSETS,
  tracks: [
    track('v1', 'video', 'Video 1', [
      clip('intro', 'ocean-sunrise', 0, 6, { keys: push(6) }),
      clip('peaks', 'misty-peaks', 6, 5, {
        transition: { type: 'flash', durationUs: 0.5 * S },
        keys: { scale: [{ atUs: 0, value: 112 }], x: [{ atUs: 0, value: 5 }, { atUs: 5 * S, value: -5 }] },
      }),
      clip('hills', 'tea-hills', 11, 5, { transition: { type: 'whip', durationUs: 0.5 * S } }),
      clip('clouds', 'above-clouds', 16, 6, { transition: { type: 'dissolve', durationUs: 1 * S }, sourceStartUs: 1 * S }),
      clip('slow', 'misty-peaks', 22, 4, { transition: { type: 'iris', durationUs: 0.8 * S }, sourceStartUs: 5 * S, speed: { num: 1, den: 2 } }),
      clip('outro', 'star-lagoon', 26, 8, { transition: { type: 'fade-black', durationUs: 1.2 * S }, keys: push(8) }),
    ]),
    track('v2', 'video', 'Video 2', [
      clip('pip', 'ocean-sunrise', 17.5, 3, {
        sourceStartUs: 3 * S,
        props: { x: 30, y: -26, scale: 30, mask: 'rectangle', maskSize: 96, maskFeather: 2 },
        keys: { opacity: [{ atUs: 0, value: 0 }, { atUs: 0.4 * S, value: 100 }, { atUs: 2.6 * S, value: 100 }, { atUs: 3 * S, value: 0 }] },
      }),
    ]),
    track('adj', 'adjustment', 'Grade', [
      { id: 'grade', name: 'Teal and orange', startUs: 0, durationUs: 34 * S, sourceStartUs: 0, props: FILTERS[1].props, effects: ['vignette'] },
    ]),
    track('t1', 'text', 'Titles', [
      title('title', 1, 4, 'ISLAND JOURNEY', { size: 13 }),
      title('sinhala', 16.8, 4, 'ශ්‍රී ලංකාව', { ...plain, size: 12, animation: 'rise' }),
      title('cta', 29, 4.5, 'Your story is waiting', { ...plain, size: 8, animation: 'fade' }),
    ]),
    track('c1', 'caption', 'Captions', [
      caption(1, 1.2, 2.6, 'Some journeys begin with a sunrise.'),
      caption(2, 5, 1.5, 'Follow misty peaks,'),
      caption(3, 6.9, 2.4, 'and walk through hills of endless green.'),
      caption(4, 10.3, 2.4, 'Stay until the stars touch the water.'),
      caption(5, 13.7, 1.6, 'Your story is waiting.'),
    ]),
    track('a1', 'audio', 'Music', [clip('music', 'music', 0, 34, { props: { volume: 55, fadeInUs: 1 * S, fadeOutUs: 3 * S } })]),
    track('a2', 'audio', 'Narration', [clip('voice', 'narration', 1.2, NARRATION_SECONDS)]),
    track('a3', 'audio', 'Sound effects', [
      clip('fx1', 'impact', 5.9, 2), clip('fx2', 'whoosh', 10.5, 1.1), clip('fx3', 'whoosh', 21.6, 1.1), clip('fx4', 'impact', 26, 2),
    ]),
  ],
})

const starter = (name: string, settings: Settings, tracks: Track[]) => (): Project =>
  structuredClone({ name, revision: 0, settings, assets: ASSETS, tracks })

export const emptyProject = (name: string, settings: Settings): Project => ({
  name, revision: 0, settings, assets: ASSETS,
  tracks: [track('v1', 'video', 'Video 1', []), track('t1', 'text', 'Titles', []), track('a1', 'audio', 'Audio 1', [])],
})

export const TEMPLATES: { id: string; name: string; description: string; poster: string; build: () => Project }[] = [
  { id: 'journey', name: 'Tourism advertisement', description: '34 s, 16:9. Intro, montage, narration, captions and outro.', poster: 'ocean-sunrise', build: demoProject },
  {
    id: 'reel', name: 'Travel reel', description: '9 s, 9:16. Three fast cuts with whip pans.', poster: 'tea-hills',
    build: starter('Travel reel', vertical, [
      track('v1', 'video', 'Video 1', ['tea-hills', 'above-clouds', 'misty-peaks'].map((a, i) =>
        clip(`r${i}`, a, i * 3, 3, { props: { scale: 317 }, ...(i ? { transition: { type: 'whip', durationUs: 0.4 * S } } : {}) }))),
      track('t1', 'text', 'Titles', [title('t', 0.3, 2.5, 'Three days\nin the hills', { ...plain, size: 6, weight: 700, animation: 'rise' })]),
      track('a1', 'audio', 'Music', [clip('m', 'music', 0, 9, { sourceStartUs: 11 * S, props: { fadeOutUs: 1 * S } })]),
    ]),
  },
  {
    id: 'opener', name: 'Film opening title', description: '8 s, 16:9. Slow push, letterbox, tracked title.', poster: 'star-lagoon',
    build: starter('Opening title', hd, [
      track('v1', 'video', 'Video 1', [clip('o', 'star-lagoon', 0, 8, { keys: push(8), effects: ['letterbox', 'grain'] })]),
      track('t1', 'text', 'Titles', [title('t', 1.5, 5, 'THE LAGOON', { size: 13 })]),
      track('a1', 'audio', 'Sound', [clip('i', 'impact', 1.4, 2)]),
    ]),
  },
  {
    id: 'credits', name: 'End credits', description: '8 s, 16:9. Rolling credits over soft footage.', poster: 'above-clouds',
    build: starter('End credits', hd, [
      track('v1', 'video', 'Video 1', [clip('o', 'above-clouds', 0, 8, { effects: ['blur'], props: { exposure: -25 } })]),
      track('t1', 'text', 'Titles', [
        title('c', 0, 8, 'Directed by\nYour name\n\nMusic\nComposer\n\nThank you', { size: 5, weight: 400, letterSpacing: 0, animation: 'none' },
          { name: 'Credits', keys: { y: [{ atUs: 0, value: 85 }, { atUs: 8 * S, value: -85 }] } }),
      ]),
    ]),
  },
]

/** The target machine from the specification, shown only while nothing is verified. */
export const DEMO_HARDWARE = { cpu: 'Intel Core i5-1135G7', gpu: 'Intel Iris Xe Graphics', ram: 'About 24 GB', codec: 'Intel Quick Sync' }
