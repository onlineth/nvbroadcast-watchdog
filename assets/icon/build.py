# /// script
# requires-python = ">=3.13"
# dependencies = ["resvg-py==0.5.0", "pillow==13.0.0"]
# ///
"""Render icon.svg and icon-paused.svg into multi-size .ico files."""

import io
from pathlib import Path

import resvg_py
from PIL import Image

SIZES = [16, 20, 24, 32, 40, 48, 64, 256]
HERE = Path(__file__).parent


def render(svg: Path, size: int) -> Image.Image:
    png = resvg_py.svg_to_bytes(svg_path=str(svg), width=size, height=size)
    return Image.open(io.BytesIO(bytes(png))).convert("RGBA")


for name in ["icon", "icon-paused"]:
    svg = HERE / f"{name}.svg"
    imgs = [render(svg, s) for s in SIZES]  # one render per size keeps small sizes crisp
    imgs[-1].save(HERE / f"{name}.ico", sizes=[(s, s) for s in SIZES], append_images=imgs[:-1])
    print(f"wrote {name}.ico")
