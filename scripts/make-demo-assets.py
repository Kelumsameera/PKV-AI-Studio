"""Generate the original demonstration media used by the browser preview.

Everything is synthesized here, so the files carry no third-party rights.
Needs numpy and the ffmpeg executable. Narration uses a Windows system voice.
Usage: python scripts/make-demo-assets.py
"""
import pathlib
import subprocess
import sys
import tempfile
import wave

import numpy as np

OUT = pathlib.Path(__file__).resolve().parent.parent / "frontend" / "public" / "demo"
W, H, FPS, SECONDS = 640, 360, 24, 8
RATE = 48000
X, Y = np.meshgrid(np.linspace(0, W / H, W, dtype=np.float32), np.linspace(0, 1, H, dtype=np.float32))
rng = np.random.default_rng(7)


def mix(a, b, t):
    t = np.clip(t, 0, 1)[..., None]
    return np.asarray(a, np.float32) * (1 - t) + np.asarray(b, np.float32) * t


def rgb(value):
    return [int(value[i:i + 2], 16) / 255 for i in (0, 2, 4)]


def ridge(x, seed, octaves=6):
    """A smooth random skyline in 0..1 sampled at x."""
    r = np.random.default_rng(seed)
    return 0.5 + sum(np.sin(x * 1.7 * 1.9**o + r.uniform(0, 6.28)) * 0.5**(o + 1.2) for o in range(octaves))


NOISE = rng.random((64, 64)).astype(np.float32)


def noise(x, y):
    x0, y0 = np.floor(x).astype(int), np.floor(y).astype(int)
    fx, fy = x - x0, y - y0
    fx, fy = fx * fx * (3 - 2 * fx), fy * fy * (3 - 2 * fy)
    n = lambda i, j: NOISE[(y0 + j) % 64, (x0 + i) % 64]
    return (n(0, 0) * (1 - fx) + n(1, 0) * fx) * (1 - fy) + (n(0, 1) * (1 - fx) + n(1, 1) * fx) * fy


def clouds(x, y):
    return sum(noise(x * 2**o, y * 2**o) * 0.5**(o + 1) for o in range(4))


def sun(cx, cy, radius):
    d = np.hypot(X - cx, Y - cy)
    return np.clip((radius - d) * 90, 0, 1), np.exp(-d * 3.2)


def ocean(t):
    horizon = 0.56
    frame = mix(rgb("27335f"), rgb("f59a5b"), Y / horizon)
    disc, glow = sun(0.95, 0.47 + t * 0.006, 0.075)
    frame += glow[..., None] * np.array([0.5, 0.25, 0.08]) + disc[..., None] * 0.6
    haze = clouds(X * 2.2 + t * 0.04, Y * 9)
    frame = mix(frame, rgb("ffd2a6"), np.clip(haze - 0.48, 0, 1) * 1.8 * (Y < horizon))
    depth = np.clip((Y - horizon) / (1 - horizon), 0.004, 1)
    wave_ = noise(X * 5 / (depth + 0.12) + t * 0.5, 5 / (depth + 0.1) + t * 1.4)
    sea = mix(rgb("b46a5c"), rgb("10233f"), depth**0.5) + (wave_[..., None] - 0.5) * 0.16
    path = np.exp(-((X - 0.95) / (0.05 + depth * 0.22))**2) * (wave_ > 0.52)
    sea += path[..., None] * np.array([0.75, 0.42, 0.2]) * (1 - depth[..., None] * 0.6)
    return np.where((Y > horizon)[..., None], sea, frame)


def layers(t, sky, colors, seed, speed, mist):
    frame = mix(rgb(sky[0]), rgb(sky[1]), Y * 1.3)
    _, glow = sun(1.25, 0.28, 0.06)
    frame += glow[..., None] * np.array([0.32, 0.24, 0.12])
    for i, color in enumerate(colors):
        depth = (i + 1) / len(colors)
        top = 0.28 + depth * 0.5 - ridge(X[0] * (1.4 + depth) + t * speed * depth, seed + i) * 0.2
        below = Y - top[None, :]
        shade = mix(rgb(color), rgb(mist), np.clip(below * 2.6, 0, 1) * 0.55 * (1 - depth * 0.6))
        shade += (noise(X * 46 + t * speed * depth * 40, Y * 60)[..., None] - 0.5) * 0.05 * depth
        frame = np.where((np.clip(below * H, 0, 1) > 0)[..., None], shade, frame)
    drift = np.clip(clouds(X * 1.5 + t * 0.07, Y * 4 + 3) - 0.45, 0, 1)
    return mix(frame, rgb(mist), drift * 1.1 * np.exp(-((Y - 0.62) / 0.2)**2))


def mountains(t):
    return layers(t, ("4a6fa5", "f3d9b8"), ("8fa3bf", "64809f", "41607d", "274158", "142635"), 3, 0.05, "dfe6ea")


def tea_hills(t):
    frame = layers(t, ("6fb0d8", "f6eccb"), ("8fb7a4", "5f9a6c", "3f8048", "2b6635", "1b4a27"), 21, 0.09, "e6efd9")
    return frame


STARS = rng.random((260, 3)).astype(np.float32)


def lagoon(t):
    horizon = 0.6
    frame = mix(rgb("050b22"), rgb("1f4f6e"), (Y / horizon)**1.6)
    band = np.exp(-((Y - 0.1 - X * 0.22) / 0.12)**2) * clouds(X * 4, Y * 5)
    frame += band[..., None] * np.array([0.3, 0.26, 0.42])
    for sx, sy, b in STARS:
        px, py = int((sx * W + t * 2.5) % W), int(sy * H * horizon)
        frame[py, px] += b * (0.75 + 0.25 * np.sin(t * 5 + b * 40))
    land = horizon - 0.02 - ridge(X[0] * 2 + 4, 40)[None, :] * 0.09
    frame = np.where(((Y > land) & (Y <= horizon))[..., None], np.array(rgb("030912")), frame)
    mirrored = np.clip(((2 * horizon - Y) * H).astype(int), 0, H - 1)
    shift = ((noise(X * 8, Y * 50 + t * 2) - 0.5) * 14).astype(int)
    cols = np.clip(np.arange(W)[None, :] + shift, 0, W - 1)
    water = frame[mirrored, cols] * 0.62 + np.array([0.0, 0.025, 0.05])
    return np.where((Y > horizon)[..., None], water, frame)


def above_clouds(t):
    frame = mix(rgb("2c4c8c"), rgb("ffbe82"), Y * 1.5)
    disc, glow = sun(0.6, 0.36, 0.055)
    frame += glow[..., None] * np.array([0.45, 0.3, 0.12]) + disc[..., None] * 0.5
    for i in range(4):
        depth = (i + 1) / 4
        n = clouds(X * (3.4 - depth * 1.8) + t * 0.16 * depth + i * 9, Y * 4 + i * 5)
        cover = np.clip((Y - 0.36 - depth * 0.15) * 5 + (n - 0.5) * 3.2, 0, 1)
        frame = mix(frame, np.array(rgb("ffe3cb")) * (1 - depth * 0.22) * (0.55 + n[..., None] * 0.75), cover * 0.85)
    return frame


def video(name, scene):
    cmd = ["ffmpeg", "-y", "-v", "error", "-f", "rawvideo", "-pix_fmt", "rgb24", "-s", f"{W}x{H}", "-r", str(FPS), "-i", "-",
           "-c:v", "libx264", "-preset", "slow", "-crf", "27", "-g", "12", "-pix_fmt", "yuv420p", "-movflags", "+faststart",
           str(OUT / f"{name}.mp4")]
    vignette = 1 - 0.28 * ((X / (W / H) - 0.5)**2 + (Y - 0.5)**2)[..., None] * 2
    p = subprocess.Popen(cmd, stdin=subprocess.PIPE)
    for i in range(FPS * SECONDS):
        p.stdin.write((np.clip(scene(i / FPS) * vignette, 0, 1) * 255).astype(np.uint8).tobytes())
    p.stdin.close()
    if p.wait():
        sys.exit(f"encoding {name} failed")


def audio(name, samples, bitrate="96k"):
    samples = samples / max(1e-6, np.abs(samples).max()) * 0.8
    with tempfile.TemporaryDirectory() as d:
        path = pathlib.Path(d) / "a.wav"
        with wave.open(str(path), "wb") as f:
            f.setnchannels(1)
            f.setsampwidth(2)
            f.setframerate(RATE)
            f.writeframes((samples * 32767).astype("<i2").tobytes())
        encode_audio(path, name, bitrate)


def encode_audio(path, name, bitrate):
    subprocess.run(["ffmpeg", "-y", "-v", "error", "-i", str(path), "-ac", "1", "-c:a", "aac", "-b:a", bitrate,
                    "-movflags", "+faststart", str(OUT / f"{name}.m4a")], check=True)


def music(seconds=40, bpm=84):
    beat = 60 / bpm
    out = np.zeros(int(seconds * RATE))

    def note(start, freq, length, gain, harmonics, attack):
        n = int(min(length, seconds - start) * RATE)
        if n <= 0:
            return
        t = np.arange(n) / RATE
        env = np.minimum(t / attack, 1) * np.clip((length - t) / (length * 0.45), 0, 1)
        out[int(start * RATE):][:n] += gain * env * sum(np.sin(2 * np.pi * freq * h * t) * a for h, a in harmonics)

    chords = [(220.0, 261.63, 329.63), (174.61, 220.0, 261.63), (261.63, 329.63, 392.0), (196.0, 246.94, 293.66)]
    for bar in range(int(seconds / (beat * 4)) + 1):
        start, chord = bar * beat * 4, chords[bar % 4]
        for f in chord:
            note(start, f, beat * 4.4, 0.16, ((1, 1), (2.003, 0.35), (3, 0.12)), 0.5)
        note(start, chord[0] / 2, beat * 4, 0.3, ((1, 1), (2, 0.2)), 0.05)
        for i in range(8):
            note(start + i * beat / 2, chord[(i * 2) % 3] * 2, beat * 0.9, 0.11, ((1, 1), (2, 0.4), (4, 0.1)), 0.006)
        if bar >= 2:
            for b in range(4):
                n = int(0.22 * RATE)
                t = np.arange(n) / RATE
                at = int((start + b * beat) * RATE)
                kick = np.sin(2 * np.pi * (48 * t + 5 * (1 - np.exp(-t * 32)))) * np.exp(-t * 18) * 0.5
                seg = out[at:at + n]
                seg += kick[:len(seg)]
    fade = np.minimum(1, np.minimum(np.arange(len(out)) / RATE / 1.5, (len(out) - np.arange(len(out))) / RATE / 3))
    return out * fade


def lowpassed_noise(n, width):
    return np.convolve(rng.normal(size=n), np.ones(width) / width, "same")


def whoosh(seconds=1.1):
    n = int(seconds * RATE)
    t = np.linspace(0, 1, n)
    return (lowpassed_noise(n, 60) * (1 - t) + lowpassed_noise(n, 8) * 0.35 * t) * np.sin(np.pi * t**1.6)**2


def impact(seconds=2.0):
    n = int(seconds * RATE)
    t = np.arange(n) / RATE
    return np.sin(2 * np.pi * (36 * t + 6 * (1 - np.exp(-t * 14)))) * np.exp(-t * 2.6) + lowpassed_noise(n, 12) * np.exp(-t * 16) * 0.8


NARRATION = ("Some journeys begin with a sunrise. "
             "Follow misty peaks, and walk through hills of endless green. "
             "Stay until the stars touch the water. "
             "Your story is waiting.")


def narration():
    with tempfile.TemporaryDirectory() as d:
        path = pathlib.Path(d) / "voice.wav"
        script = ("Add-Type -AssemblyName System.Speech; $s = New-Object System.Speech.Synthesis.SpeechSynthesizer; $s.Rate = -2; "
                  f"$s.SetOutputToWaveFile('{path}'); $s.Speak('{NARRATION}'); $s.Dispose()")
        subprocess.run(["powershell", "-NoProfile", "-Command", script], check=True)
        encode_audio(path, "narration", "64k")


if __name__ == "__main__":
    OUT.mkdir(parents=True, exist_ok=True)
    for title, scene_ in (("ocean-sunrise", ocean), ("misty-peaks", mountains), ("tea-hills", tea_hills),
                          ("star-lagoon", lagoon), ("above-clouds", above_clouds)):
        video(title, scene_)
    audio("music", music())
    audio("whoosh", whoosh(), "64k")
    audio("impact", impact(), "64k")
    narration()
