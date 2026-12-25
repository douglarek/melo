# Tray icons

The app embeds two PNGs:

- `tray-template.png` is the macOS menu bar icon: a black-on-transparent
  record and tonearm glyph. `mygo.NewTray` tints it for light and dark menu
  bars. The image is 36×36 pixels, which is 18 points at 2×.
- `tray-color.png` is the Linux and Windows notification-area icon. It is
  a 64×64 dark tile with a simplified gold record, eclipse arc and tonearm,
  keeping the detail legible at tray sizes.

The SVGs are the editable sources. After changing an SVG, regenerate its PNG
with any SVG rasterizer; keep the black-on-transparent background for the
template and preserve the PNG dimensions. Then rebuild the app. No Go code
changes are needed.
