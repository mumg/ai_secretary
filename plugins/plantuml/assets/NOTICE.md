# Bundled artwork and font

`icon.png` is the 270 × 270 PNG site icon from [plantuml.org](https://plantuml.org/),
downloaded on 2026-11-02 without modification:

https://plantuml.org/wp-content/uploads/2026/09/cropped-Green-Blue-Minimalist-Modern-Medical-Clinics-Logo-2-270x270.png

The artwork remains the property of its respective owner; the plugin's MIT
license does not relicense it. `npm run build` copies these exact bytes to
`dist/icon.png`. The build and plugin require no network access to obtain it.

`fonts/Arimo.ttf` and `fonts/LICENSE.txt` are the same fallback font and SIL Open
Font License distributed with the Office plugin. A separate copy keeps this
plugin independent at installation and execution time. The build embeds the font
in its entrypoint; system fonts are neither read nor installed.

`resvg-LICENSE.txt` accompanies resvg WASM 2.6.2. The package includes this license,
the font license, the SDK license and dependency notices in
`dist/THIRD_PARTY_NOTICES.txt`.
