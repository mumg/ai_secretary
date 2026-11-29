# PlantUML plugin

Self-contained Node.js renderer built on
[`@plantuml/core`](https://www.npmjs.com/package/@plantuml/core). It uses the
existing binary tool protocol and `preview_format: "pages"` to deliver PNG to
the originating AI chat. Installation needs a host that already supports that
generic preview format; this plugin changes no host contracts.

The runtime bundles PlantUML, its Viz.js layout engine, themes, emoji, OpenIconic,
resvg WASM and the Arimo font. Rendering needs no Java, external server or network
access. Each call gets an isolated engine context with its own DOM and text
measurements; only the signed SDK worker communicates with the host.

## Build and test

From the repository root, with Node.js 24 or newer:

```sh
npm ci --ignore-scripts --prefix plugins/plantuml
npm run build --prefix plugins/plantuml
npm test --prefix plugins/plantuml
python3 plugins/plantuml/build_plugin.py
```

The installable archive is `dist/plantuml-1.0.1.secretary-plugin`. The archive
contains one bundled entrypoint, an icon, tool metadata and dependency notices.
It contains no native executables or `node_modules`. `package.json` is the source
of the plugin version; `build_plugin.py` writes the manifest and file hashes.

Install the archive through Settings → Plugins. There is no source connection,
configuration wizard or credential setup. Ask the AI chat to show a PlantUML
diagram; the catalog exposes `preview_plantuml` qualified by the installation's
actual instance ID.

## Tool invocation

`tools.json` declares the tool's executable schema. Example arguments:

```json
{
  "source": "@startuml\nparticipant Client\nparticipant Service\nClient -> Service : Request\nService --> Client : Response\n@enduml",
  "title": "Обмен сообщениями",
  "dark": false,
  "width": 1600
}
```

`source` contains one complete diagram. `width` is a maximum raster width,
between 320 and 2048 pixels; small diagrams are enlarged at most twice. The PNG
uses an opaque background for readability in the chat. Instead of `source`,
callers can pass `context_id` and `context_revision` for a saved working object
containing `source`; the host resolves that object before invoking the plugin.
The handler does not browse chat memory.

The worker returns a separate `preview_output` with one PNG page (`key: diagram`,
`position: 0`) and ordinary result metadata containing `width` and `height`.
The host stores the image and supplies its authenticated chat URL. The plugin
creates no downloadable document or invented URL and has no export companion.

Source validation limits each request to 50,000 characters and 2,000 lines.
The engine has a 15-second rendering deadline; the resulting raster stays within
the host's dimension, pixel-count and 4 MiB page limits. Syntax error pictures
are rejected as failures. The worker logs only the error type, never diagram
source or rendered bytes. Its generic execution-error message comes from the
existing SDK.

Use self-contained diagrams. Includes, remote data, local files and optional
external libraries such as C4/AWS are unavailable. Standard bundled themes and
icons remain available. Arimo supplies text metrics and rendering independently
of fonts installed on the host; changing PlantUML font-family names does not
install or fetch additional fonts.

## Verification

The Node tests render actual diagrams, exercise error handling and cancellation,
and inspect PNG dimensions/backgrounds. They also check the SDK completion
envelope. After building, they execute the bundle with Node's permission model
allowing reads of only its entrypoint and verify the packaged manifest and hashes.

Transport and lifecycle references:
[tool integration](../../plugin-sdk/TOOLS.md),
[preview behavior](../../requirements/chat/chat-previews.md),
[tool packages](../../requirements/plugins/tool-packages.md).
