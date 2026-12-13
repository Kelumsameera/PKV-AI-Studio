"""Build and export the 60-second demonstration film with the command line alone.

All footage, music and sounds come from scripts/make-demo-assets.py, so nothing in it
has third-party rights. Needs a finished build (scripts/build.ps1) and Pillow.
Usage: python scripts/make-demo-project.py [folder]
"""
import json
import os
import shutil
import subprocess
import sys
from pathlib import Path

from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parent.parent
DATA = Path(os.environ["LOCALAPPDATA"]) / "PKV-AI-Studio"
OUT = Path(sys.argv[1] if len(sys.argv) > 1 else DATA / "Demo")
PKV = DATA / "Build" / "pkv-video.exe"
ENV = {**os.environ, "PKV_FFMPEG_DIR": os.environ.get("PKV_FFMPEG_DIR", str(DATA / "Dependencies" / "ffmpeg" / "bin"))}
PROJECT = OUT / "Island Journey 60s.json"


def us(seconds):
    return round(seconds * 1_000_000)


ops = []


def op(kind_, /, **params):
    ops.append({"op": kind_, "params": {k: v for k, v in params.items() if v is not None}})


def keys(clip, **properties):
    for name, points in properties.items():
        for at, value, *ease in points:
            op("keyframe.add", clipId=clip, property=name, atUs=us(at), value=value, ease=ease[0] if ease else None)


def logo(path):
    """The product's own mark on a transparent background, drawn at four times its size."""
    scale = 64
    image = Image.new("RGBA", (32 * scale, 32 * scale))
    draw = ImageDraw.Draw(image)
    at = lambda *points: [(x * scale, y * scale) for x, y in points]
    draw.rounded_rectangle([0, 0, 32 * scale - 1, 32 * scale - 1], 7 * scale, "#10203a")
    draw.polygon(at((8, 7), (8, 25), (14, 21), (14, 16.5), (25, 16)), "#3d8bff")
    draw.polygon(at((14, 16.5), (14, 21), (25, 16)), "#22c9b7")
    image.resize((512, 512), Image.LANCZOS).save(path)


def subtitles(path):
    cues = [(1.2, 3.8, "Some journeys begin with a sunrise."), (5, 6.5, "Follow misty peaks,"), (6.9, 9.3, "and walk through hills of endless green."),
            (10.3, 12.7, "Stay until the stars touch the water."), (13.7, 15.3, "Your story is waiting."),
            (24, 27, "මීදුම් පිරුණු කඳු අතරින්"), (39.5, 42.5, "තරු සහ මුහුද හමුවන තැන")]
    stamp = lambda t: f"00:00:{int(t):02d},{round(t % 1 * 1000):03d}"
    path.write_text("\n".join(f"{i}\n{stamp(a)} --> {stamp(b)}\n{text}\n" for i, (a, b, text) in enumerate(cues, 1)), encoding="utf-8")


def build():
    media = OUT / "media"
    media.mkdir(parents=True, exist_ok=True)
    for file in (ROOT / "frontend" / "public" / "demo").iterdir():
        shutil.copy2(file, media)
    logo(media / "logo.png")
    subtitles(media / "subtitles.srt")

    op("settings.update", width=1920, height=1080, fps={"num": 30, "den": 1})
    for name in ("ocean-sunrise.mp4", "misty-peaks.mp4", "tea-hills.mp4", "above-clouds.mp4", "star-lagoon.mp4", "logo.png", "music.m4a", "narration.m4a", "whoosh.m4a", "impact.m4a"):
        op("media.import", id=name.split(".")[0], path=str(media / name))
    for id, kind, name in (("v1", "video", "Footage"), ("v2", "video", "Picture in picture"), ("v3", "video", "Logo"), ("grade", "adjustment", "Grade"),
                           ("t1", "text", "Titles"), ("t2", "text", "Second titles"), ("c1", "caption", "Subtitles"),
                           ("music", "audio", "Music"), ("voice", "audio", "Narration"), ("fx", "audio", "Sound effects")):
        op("track.add", id=id, kind=kind, name=name)

    def shot(id, asset, start, length, source=0.0, transition=None, seconds=0.6, look=None):
        op("clip.add", id=id, trackId="v1", assetId=asset, startUs=us(start), sourceStartUs=us(source), durationUs=us(length))
        if transition:
            op("transition.add", clipId=id, type=transition, durationUs=us(seconds))
        if look:
            op("look.apply", clipId=id, look=look)

    # Opening: out of blur, then a slow push towards the sun.
    shot("opening", "ocean-sunrise", 0, 6)
    op("effect.apply", clipId="opening", effect="blur", amount=0)
    keys("opening", fxBlur=[(0, 260, "cubic-bezier(0.16,1,0.3,1)"), (1.5, 0)], opacity=[(0, 0), (0.7, 100)], scale=[(0, 100), (6, 114)])
    op("effect.apply", clipId="opening", effect="flare", amount=60)
    shot("peaks", "misty-peaks", 6, 5, transition="flash", seconds=0.5, look="pan")
    # Fast, slow and fast again inside one shot.
    shot("ramp", "tea-hills", 11, 5, transition="whip", seconds=0.5, look="impact")
    op("clip.ramp", clipId="ramp", preset="hero")
    shot("clouds", "above-clouds", 16, 6, 1, "dissolve", 1, "pull")
    # Slow motion at half speed.
    shot("slow", "misty-peaks", 22, 2.5, 5)
    op("clip.speed", clipId="slow", speed={"num": 1, "den": 2})
    op("transition.add", clipId="slow", type="iris", durationUs=us(0.8))
    op("look.apply", clipId="slow", look="dream")
    # The sun sets again: the same shot backwards.
    shot("reverse", "ocean-sunrise", 27, 5, 1, "zoom", 0.6, "golden-light")
    op("clip.reverse", clipId="reverse")
    shot("freeze", "tea-hills", 32, 4, 2, "spin", 0.6, "zoom-punch")
    op("clip.freeze", clipId="freeze", atUs=us(34.5), durationUs=us(1.5), newId="held")
    op("look.apply", clipId="held", look="silent-era")
    shot("lagoon", "star-lagoon", 37.5, 5.5, 0, "burn", 0.8, "passing-light")
    shot("glitch", "above-clouds", 43, 4, 3, "shutter", 0.6, "glitch-hit")
    op("effect.apply", clipId="glitch", effect="handheld", amount=120)
    # Outro: slowed down, pulling out, and away to black.
    shot("outro", "star-lagoon", 47, 7.8, 0, "fade-black", 1.2)
    op("clip.speed", clipId="outro", speed={"num": 3, "den": 5})
    keys("outro", scale=[(0, 120), (13, 100)], opacity=[(11.6, 100), (13, 0)])

    op("clip.add", id="pip", trackId="v2", assetId="tea-hills", startUs=us(18), sourceStartUs=us(3), durationUs=us(3.5))
    op("clip.update", clipId="pip", props={"x": 30, "y": -24, "scale": 32, "maskSize": 96, "maskFeather": 2}, mask="rectangle")
    keys("pip", opacity=[(0, 0), (0.4, 100), (3.1, 100), (3.5, 0)], rotation=[(0, -6, "out"), (0.8, 0)])

    # The logo turns and grows into place over the outro.
    op("clip.add", id="logo", trackId="v3", assetId="logo", startUs=us(54), sourceStartUs=0, durationUs=us(6))
    op("clip.update", clipId="logo", props={"y": -17})
    keys("logo", scale=[(0, 0, "cubic-bezier(0.34,1.56,0.64,1)"), (0.9, 24)], rotation=[(0, -90, "out"), (0.9, 0)], opacity=[(0, 0), (0.3, 100), (5, 100), (5.8, 0)])

    op("clip.insert", trackId="grade", clip={"id": "look", "name": "Teal and orange", "startUs": 0, "durationUs": us(60), "sourceStartUs": 0,
        "props": {"contrast": 14, "saturation": 18, "temperature": 10, "shadows": -10, "highlights": 8, "fxVignette": 70, "fxGrain": 35}, "effects": ["vignette", "grain", "letterbox"]})

    def title(id, track, start, length, content, size, weight=600, spacing=0.0, animation="rise", y=0, background=False):
        op("text.add", id=id, trackId=track, startUs=us(start), durationUs=us(length), content=content, size=size, weight=weight, letterSpacing=spacing, animation=animation, background=background, y=y)

    title("title", "t1", 1.2, 4.2, "ISLAND JOURNEY", 9, 300, 0.35, "tracking", -20)
    title("sinhala", "t1", 16.8, 4.4, "ශ්‍රී ලංකාව", 13, 700)
    title("sinhala-sub", "t2", 17.6, 3.6, "The island of light", 5, 400, 0.1, "fade", 12)
    title("typed", "t1", 32.6, 4.4, "Hold on to every moment", 7, 500, 0, "typewriter")
    title("ayubowan", "t1", 48.5, 4.5, "ආයුබෝවන්", 12, 700)
    title("cta", "t1", 54.8, 4.6, "Your story is waiting", 8, 600, 0, "fade", 8)
    title("cta-sub", "t2", 55.4, 4, "Made with PKV AI Studio", 3.6, 400, 0.12, "fade", 18)
    op("captions.import", trackId="c1", path=str(media / "subtitles.srt"))

    def sound(id, track, asset, start, length, source=0.0, **props):
        op("clip.add", id=id, trackId=track, assetId=asset, startUs=us(start), sourceStartUs=us(source), durationUs=us(length))
        if props:
            op("clip.update", clipId=id, props=props)

    sound("music-1", "music", "music", 0, 36, volume=70, fadeInUs=us(1), fadeOutUs=us(1.5))
    op("track.add", id="music-b", kind="audio", name="Music, second part")
    sound("music-2", "music-b", "music", 34.5, 25.5, 11, volume=70, fadeInUs=us(1.5), fadeOutUs=us(4))
    sound("voice-1", "voice", "narration", 1.2, 14.98)
    op("clip.normalize", clipId="voice-1", lufs=-16)
    op("track.audio", trackId="voice", lowDb=-3, highDb=2, compress=30)
    for track in ("music", "music-b"):
        op("track.audio", trackId=track, duckUnder="voice", duckDb=9)
    for i, (asset, at) in enumerate([("impact", 5.9), ("whoosh", 10.5), ("whoosh", 21.6), ("whoosh", 26.5), ("whoosh", 31.6), ("impact", 34.5), ("whoosh", 37.1), ("impact", 43), ("whoosh", 53.8), ("impact", 54.8)]):
        sound(f"fx-{i}", "fx", asset, at, 1.0 if asset == "whoosh" else (1.9 if at != 34.5 else 1.9), volume=70)


def run(*args):
    return subprocess.run([str(PKV), *map(str, args)], env=ENV, check=True, text=True, encoding="utf-8", stdout=subprocess.PIPE).stdout


if __name__ == "__main__":
    if PROJECT.exists():
        sys.exit(f"{PROJECT} already exists. Choose another folder.")
    build()
    run("project", "create", PROJECT, "--name", "Island Journey, 60 seconds")
    script = OUT / "edit-script.json.txt"
    script.write_text(json.dumps({"operations": ops}, ensure_ascii=False, indent=1), encoding="utf-8")
    run("script", "execute", PROJECT, script)
    print(f"{len(ops)} operations applied to {PROJECT}")
    print(run("render", PROJECT, "-o", PROJECT.with_suffix(".mp4"), "--quality", "high", "--json"))
