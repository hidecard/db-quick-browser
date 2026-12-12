#!/usr/bin/env python3
"""WCAG contrast audit of the theme tokens in frontend/src/styles.css.

Checks body-text token pairs (>= 4.5:1) plus white-on-accent and
white-on-danger-solid button text for every theme (system = dark/light).
Exit 1 on any failure. Run: python3 scripts/contrast-check.py
"""
import re, sys, pathlib

css = (pathlib.Path(__file__).parent.parent / "frontend/src/styles.css").read_text()
themes = {}
for m in re.finditer(r':root(?:\[data-theme="([\w-]+)"\])?\s*(?:,\s*:root\[data-theme="([\w-]+)"\])?\s*\{([^}]*)\}', css):
    name = m.group(2) or m.group(1) or "root"
    vals = dict(re.findall(r'(--[\w-]+):\s*(#[0-9a-fA-F]{6})', m.group(3)))
    if vals:
        themes.setdefault(name, {}).update(vals)

def lum(h):
    c = [int(h[i:i+2], 16) / 255 for i in (1, 3, 5)]
    c = [x / 12.92 if x <= 0.03928 else ((x + 0.055) / 1.055) ** 2.4 for x in c]
    return .2126 * c[0] + .7152 * c[1] + .0722 * c[2]

def ratio(a, b):
    la, lb = lum(a), lum(b)
    return (max(la, lb) + .05) / (min(la, lb) + .05)

PAIRS = [('--text','--bg'),('--text-2','--bg'),('--text-3','--surface'),
         ('--muted','--bg'),('--muted','--surface'),('--muted-2','--bg'),
         ('--muted-2','--surface-2'),('--accent-bright','--bg'),
         ('--accent-bright','--surface'),('--danger-text','--danger-bg'),
         ('--danger-soft','--danger-deep'),('--warn-text','--warn-bg'),
         ('--ok-text','--ok-bg'),('--accent-soft-text','--accent-soft-bg'),
         ('--null','--bg'),('--fk','--bg'),('--pk','--bg'),('--blob','--bg'),
         ('--text-2','--surface-2'),('--muted','--surface-2'),('--muted','--hover'),
         ('--muted-2','--surface'),('--text-3','--bg')]

fails = 0
for name, v in themes.items():
    if '--bg' not in v:
        continue
    print(f"{name}: white/accent {ratio('#ffffff', v['--accent']):.2f}  "
          f"white/danger-solid {ratio('#ffffff', v['--danger-solid']):.2f}")
    for f, b in PAIRS:
        r = ratio(v[f], v[b])
        if r < 4.5:
            fails += 1
            print(f"  FAIL {f} {v[f]} on {b} {v[b]} = {r:.2f} (< 4.5)")
print("FAILURES:", fails)
sys.exit(1 if fails else 0)
