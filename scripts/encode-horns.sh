#!/usr/bin/env bash
# Encode the recorded horns: a folder of <key>.wav (or .mp3, .m4a, .flac, .aiff) in, cmd/referee/web/horns/<key>.m4a out.
#   scripts/encode-horns.sh <folder of recordings> [<out folder>]
# The keys are the horns' keys in cmd/referee/honk.go: car train oldschool truck ship musical scooter
# bus clown police bike. A key with no file keeps the .m4a it has. Any rate or channel count is taken
# (afconvert makes it mono, 44.1 kHz). Leading and trailing silence (under -40 dB) is cut, leaving 20 ms,
# and a horn over 3.0 s is cut there with a 120 ms fade-out. Each horn is brought to the same loudness (RMS of its loudest 300 ms, -9.5 dBFS) with a soft limiter, so a quiet bell and a loud ah-oo-ga sit together; then AAC, 64 kbps (less for a long horn, to stay under 25 KB),
# which iPhone Safari and Chrome both play. Needs macOS afconvert and python3; no other tool.
# Prints each horn's level before and after, and its size; a file over 25 KB fails (the Go test holds
# the same limit). Source WAVs stay outside the repo; only the .m4a files are committed.
set -euo pipefail
in="${1:?usage: encode-horns.sh <folder of <key>.wav> [<out folder>]}"
out="${2:-$(cd "$(dirname "$0")/.." && pwd)/cmd/referee/web/horns}"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
mkdir -p "$out"
exec python3 -I - "$in" "$out" "$tmp" <<'PY'
import array, math, os, subprocess, sys, wave
src, out, tmp = sys.argv[1:4]
KEYS = "car train oldschool truck ship musical scooter bus clown police bike".split()
TARGET, CEIL, MAXB = -9.5, 0.7, 25 * 1024
SIL, PAD, MAXS, FADE = 0.01, 882, 3 * 44100, 5292   # -40 dB; 20 ms; 3.0 s; 120 ms   # dBFS RMS; limiter ceiling (leaves room for AAC overshoot)
db = lambda x: 20 * math.log10(max(x, 1e-9))
def read(f):
    w = wave.open(f); return array.array('h', w.readframes(w.getnframes()))
def level(a):  # (RMS of the loudest 300 ms in dBFS, peak in dBFS): a bell is one strike and a long ring, so a whole-file RMS would read it as silence
    sq = [0.0]
    for x in a: sq.append(sq[-1] + (x / 32768) ** 2)
    n = min(13230, len(a)); best = max(sq[i + n] - sq[i] for i in range(0, len(a) - n + 1, 441))
    return db(math.sqrt(best / n)), db(max(map(abs, a)) / 32768)
def limit(x, g):  # linear to 0.6, then a tanh knee up to the ceiling
    y = x * g; a = abs(y)
    if a > 0.6: a = 0.6 + (CEIL - 0.6) * math.tanh((a - 0.6) / (CEIL - 0.6))
    return math.copysign(a, y)
bad = 0
print(f"{'horn':10s} {'before: s':>9s} {'rms/peak':>14s} {'after: s':>9s} {'rms/peak':>14s} {'gain':>7s} bytes")
for k in KEYS:
    f = next((os.path.join(src, k + e) for e in ('.wav', '.mp3', '.m4a', '.flac', '.aiff', '.aif') if os.path.exists(os.path.join(src, k + e))), None)
    if not f:
        print(f"{k:10s} no recording: the .m4a it has is kept"); continue
    mono = os.path.join(tmp, k + '-in.wav')
    subprocess.run(['afconvert', '-f', 'WAVE', '-d', 'LEI16@44100', '-c', '1', f, mono], check=True)
    a = read(mono); r0, p0 = level(a); d0 = len(a) / 44100
    loud = [i for i, x in enumerate(a) if abs(x) / 32768 >= SIL]
    if not loud: print(f"{k:10s} silent: skipped"); bad += 1; continue
    a = a[max(0, loud[0] - PAD):loud[-1] + PAD + 1]
    if len(a) > MAXS:
        a = a[:MAXS]
        for i in range(FADE): a[MAXS - FADE + i] = int(a[MAXS - FADE + i] * (1 - (i + 1) / FADE))
    d1 = len(a) / 44100
    # The gain brings the RMS to the target, but never drives the peaks more than 6 dB into the limiter:
    # a sparse horn (a bell, mostly its decay) would otherwise lift its noise floor, not its sound.
    gmax = 10 ** ((db(CEIL) + 6 - p0) / 20)
    g = min(10 ** ((TARGET - r0) / 20), gmax)
    for _ in range(12):  # the limiter takes some level: raise the gain until the RMS lands
        b = array.array('h', [int(limit(x / 32768, g) * 32767) for x in a])
        if abs(level(b)[0] - TARGET) < 0.3 or g >= gmax: break
        g = min(g * 10 ** ((TARGET - level(b)[0]) / 20), gmax)
    n = os.path.join(tmp, k + '.wav')
    w = wave.open(n, 'wb'); w.setnchannels(1); w.setsampwidth(2); w.setframerate(44100); w.writeframes(b.tobytes()); w.close()
    m4a = os.path.join(out, k + '.m4a')
    subprocess.run(['afconvert', '-f', 'm4af', '-d', 'aac', '-b', str(int(min(64000, MAXB * 0.75 * 8 / d1))), '-s', '0', n, m4a], check=True)
    dec = os.path.join(tmp, k + '-dec.wav')
    subprocess.run(['afconvert', '-f', 'WAVE', '-d', 'LEI16@44100', m4a, dec], check=True)
    r2, p2 = level(read(dec)); size = os.path.getsize(m4a)
    flag = '' if size <= MAXB else '  OVER 25 KB'
    bad += size > MAXB
    print(f"{k:10s} {d0:9.2f} {r0:6.1f} /{p0:6.1f} {d1:9.2f} {r2:6.1f} /{p2:6.1f} {db(g):+7.1f} {size}{flag}")
sys.exit(1 if bad else 0)
PY
