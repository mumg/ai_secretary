# Mermaid plugin

An offline PNG preview tool for AI Secretary chat, using
[beautiful-mermaid](https://github.com/lukilabs/beautiful-mermaid) and resvg WASM.
It uses the existing binary protocol and `preview_format: "pages"`; the host
must already support that format. No host or shared-contract changes are needed.

Supported Mermaid families are flowchart/graph, sequenceDiagram,
stateDiagram/stateDiagram-v2, classDiagram, erDiagram and xychart-beta.
This is a subset renderer with its own layout, not the full browser mermaid.js
engine. Pie, Gantt, mindmap, gitGraph and other families are rejected. Advanced
syntax and rendering can differ from mermaid.js. Configuration directives,
frontmatter, click handlers, HTML labels and external resources are unavailable.

## Build and test

From the repository root, using Node.js 24 or newer:

```sh
npm ci --ignore-scripts --prefix plugins/mermaid
npm run build --prefix plugins/mermaid
npm test --prefix plugins/mermaid
python3 plugins/mermaid/build_plugin.py
```

The result is `dist/mermaid-1.0.1.secretary-plugin`, containing the bundled
entrypoint, icon, executable tool schema and dependency notices. The build
embeds all runtime resources and generates the manifest with file hashes.
There are no native executables, browsers or runtime downloads.

Install the archive through Settings → Plugins. There is no source connection,
configuration wizard or credential setup. The catalog exposes `preview_mermaid`
qualified by the installation's actual instance ID.

## Invocation

Example arguments:

```json
{
  "source": "flowchart TD\nA[Запрос] --> B{Проверка}\nB -->|Готово| C[Результат]",
  "title": "Учебная схема",
  "dark": false,
  "width": 1600
}
```

Pass one diagram, optionally inside a Mermaid Markdown fence. Newline-separated
statements and ordinary semicolon-separated flowcharts work. `width` limits the
PNG width to 320–2048 pixels; small diagrams are enlarged at most twice.
The renderer uses an opaque background and an embedded Arimo font.

Instead of `source`, callers may supply `context_id` and `context_revision` for
a saved working object containing `source`. The host resolves the reference
before invoking the plugin; the plugin cannot browse chat memory. `title`,
`dark` and `width` use the existing context-override annotation in the tool schema.

The handler returns one `preview_output.pages` PNG with key `diagram` and
position 0. Its ordinary result contains only `width` and `height`; the SDK
separates image bytes from the model-visible result. The host saves the PNG and
provides the authenticated chat image URL. The plugin has no export companion
and does not claim to create a downloadable document.

## Execution and verification

Each diagram renders in a fresh VM context with a bounded synchronous layout
deadline. Calls accept at most 50,000 characters and 2,000 lines. Output stays
within the existing host dimension, pixel-count and 4 MiB PNG limits. The SVG
adapter resolves CSS variables and color mixtures to fixed paint values and
removes web-font imports. SVG scripts, external images and links are rejected.
Logs contain error types, not diagram source or image bytes. Execution failures
use the existing SDK's generic error message.

Tests render real examples of all supported families, inspect decoded PNG
pixels, exercise cancellation and layout limits, verify SDK completion and run
the bundled plugin with reads allowed only for its entrypoint. Package tests
verify manifest versions, icon and file hashes.

Transport references: [SDK tools](../../plugin-sdk/TOOLS.md),
[chat previews](../../requirements/chat-previews.md),
[tool packages](../../requirements/plugins/tool-packages.md).
