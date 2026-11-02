# Icon, font and rasterizer

`icon.svg` is the Mermaid project favicon, downloaded without modification on
2026-11-02 from the Mermaid repository:

https://raw.githubusercontent.com/mermaid-js/mermaid/develop/docs/public/favicon.svg

Mermaid is MIT-licensed; its license is copied in `mermaid-LICENSE.txt` and
included in the packaged notices. The build rasterizes this SVG to a 256 × 256
PNG for the plugin manifest. It downloads nothing at build or runtime.

`fonts/Arimo.ttf` and `fonts/LICENSE.txt` are a separate copy of the project's
existing Arimo fallback font, under the SIL Open Font License. The entrypoint
embeds its bytes; the renderer does not install or read system fonts.

`resvg-LICENSE.txt` is the MPL-2.0 license for resvg WASM 2.6.2. Dependency,
font, icon, rasterizer and SDK licenses are included in
`dist/THIRD_PARTY_NOTICES.txt`.
