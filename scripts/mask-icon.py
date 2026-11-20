#!/usr/bin/env python3
"""Fit full-bleed artwork into the macOS app-icon grid (Big Sur+):
1024x1024 canvas, 824x824 rounded-square tile centered (100px margin), corner radius ~185px,
soft drop shadow. Usage: mask-icon.py SRC.png OUT.png [crop_fraction]"""
import sys
from PIL import Image, ImageDraw, ImageFilter

src, out = sys.argv[1], sys.argv[2]
crop = float(sys.argv[3]) if len(sys.argv) > 3 else 1.0   # <1 zooms in on the artwork's center
S, TILE, R, SS = 1024, 824, 185, 4                         # SS = supersampling for smooth corners
M = (S - TILE) // 2

art = Image.open(src).convert("RGBA")
w, h = art.size; c = int(min(w, h) * crop)
art = art.crop(((w - c) // 2, (h - c) // 2, (w + c) // 2, (h + c) // 2)).resize((TILE, TILE), Image.LANCZOS)

mask = Image.new("L", (TILE * SS, TILE * SS), 0)
ImageDraw.Draw(mask).rounded_rectangle((0, 0, TILE * SS - 1, TILE * SS - 1), radius=R * SS, fill=255)
mask = mask.resize((TILE, TILE), Image.LANCZOS)

canvas = Image.new("RGBA", (S, S), (0, 0, 0, 0))
shadow = Image.new("RGBA", (S, S), (0, 0, 0, 0))
shadow.paste((0, 0, 0, 90), (M, M + 10), mask)
canvas = Image.alpha_composite(canvas, shadow.filter(ImageFilter.GaussianBlur(14)))
tile = Image.new("RGBA", (S, S), (0, 0, 0, 0)); tile.paste(art, (M, M), mask)
Image.alpha_composite(canvas, tile).save(out)
