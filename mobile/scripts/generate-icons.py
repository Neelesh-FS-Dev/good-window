# Regenerates assets/icon.png, assets/adaptive-icon.png and assets/splash.png from the palette in design/tokens.json.
# Needs Pillow: python3 -m venv .venv-icons && .venv-icons/bin/pip install pillow && .venv-icons/bin/python scripts/generate-icons.py
from PIL import Image, ImageDraw

TEAL = (7, 94, 117, 255)      # primary, light theme
SUN = (248, 237, 204, 255)    # scoreFair bg
PALE = (227, 242, 214, 255)   # scoreGood bg
BG = (245, 248, 250, 255)     # background, light theme


def mark(size, base_bg):
    img = Image.new("RGBA", (size, size), base_bg)
    d = ImageDraw.Draw(img)
    cx, horizon, r = size / 2, size * 0.62, size * 0.22
    d.ellipse([cx - r, horizon - r, cx + r, horizon + r], fill=SUN)
    d.rectangle([0, horizon, size, size], fill=PALE)
    d.rectangle([0, horizon, size, horizon + size * 0.02], fill=TEAL)
    return img


mark(1024, TEAL).save("assets/icon.png")
fg = Image.new("RGBA", (1024, 1024), (0, 0, 0, 0))
inner = mark(680, (0, 0, 0, 0))
fg.paste(inner, (172, 172), inner)  # inside the 66% Android safe zone
fg.save("assets/adaptive-icon.png")
mark(1024, BG).resize((600, 600)).save("assets/splash.png")
print("icons written")
