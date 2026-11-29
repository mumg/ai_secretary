# Mermaid plugin

The official Mermaid 12.3.0 parser and layout engine run in a fresh local
jsdom/VM context. An adapter measures text with the embedded Arimo font and SVG
geometry with resvg WASM. The same rasterizer creates the chat preview.

Supported behavior and limits are defined in
[the Mermaid requirements](../../requirements/plugins/mermaid.md).
The plugin uses the existing `preview_format: "pages"` transport;
no host or shared-contract change is needed.

## Build and test

From the repository root, using Node.js 24 or newer:

```sh
npm ci --ignore-scripts --prefix plugins/mermaid
npm run build --prefix plugins/mermaid
npm test --prefix plugins/mermaid
python3 plugins/mermaid/build_plugin.py
```

The result is `dist/mermaid-1.0.3.secretary-plugin`. The build embeds the complete
engine (including its lazy diagram modules), jsdom's stylesheet, CSS parser data,
font and WASM into the entrypoint. `offline-dom-build.mjs` rewrites jsdom's fixed
stylesheet loader and CSS parser JSON imports at build time, and removes the
unused synchronous XMLHttpRequest worker path. These transformations fail if
the pinned dependency's loader changes.

The package includes an icon, executable tool schema and dependency notices.
Install or update it through Settings → Plugins. The catalog exposes
`preview_mermaid` qualified by the installation's actual instance ID.

## Execution

`source`, `title`, `dark`, `width`, `context_id` and `context_revision` retain
their existing meanings. For example:

```json
{
  "source": "C4Context\nPerson(user, \"Пользователь\")\nSystem(app, \"Система\")\nRel(user, app, \"Использует\")",
  "title": "Учебный контекст"
}
```

The host resolves working-context references before invoking the plugin.
The result contains dimensions and one `preview_output.pages` PNG with key
`diagram`; the SDK separates image bytes from the model-visible result.

The browser bundle targets ES2016 so async functions use the render-specific
Promise scheduler. Each continuation re-enters the VM under its remaining time
budget, including Promise callbacks and timers. This preserves the deadline
across asynchronous layouts without a worker or a child process. Runtime DOM
resources are disabled; strict Mermaid sanitization and the SVG raster adapter
apply before producing an image.

Tests inspect PNG pixels, render native C4 and other built-in families, check
font metrics, cancellation and runaway continuations, and execute the built
bundle with reads allowed only for the entrypoint. Package checks verify
versions, icons and hashes.

Transport references: [SDK tools](../../plugin-sdk/TOOLS.md),
[chat previews](../../requirements/chat/chat-previews.md),
[tool packages](../../requirements/plugins/tool-packages.md).
