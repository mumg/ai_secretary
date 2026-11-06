# draw.io

Product behavior is specified in [requirements](../../requirements/plugins/drawio.md).
The package contains the official pinned draw.io web application, C4 layout
library, editor bridge and on-demand tool worker.

Build with Node 24: `npm ci --ignore-scripts && npm run build`, then
`python3 build_plugin.py`. Downloads occur only during the build; their SHA-256
is pinned in `upstream.json`. Runtime resources are local.

The imported layout also handles ordinary graphs: SCC layers are used when C4
attributes are absent. Tables remain composite objects; annotations and floating
edges are preserved and reported. Layout is explicit and never a side effect of
an ordinary text edit. The worker can be cancelled and its result undone.

Run `npm test` after building. For browser integration, extract the package's
`dist/editor.zip` to a temporary artifact directory, set `DRAWIO_EDITOR_ASSETS`
to that directory and `EDITOR_TEST_BROWSER` to Chromium, then run
`node --test browser-check.mjs`. This exercises the opaque iframe, native Undo,
offline PNG export and API isolation. The generic server test `TestEditorBuiltPackage`
accepts `TEST_EDITOR_PACKAGE`, `TEST_EDITOR_CREATE_TOOL` and
`TEST_EDITOR_CREATE_ARGUMENTS`, with optional `TEST_EDITOR_STEPS` (an array of
`{tool, arguments}` invocations receiving the current `file_id`); it checks leased execution, revisions, real PNG
rendering and reuse by the Office package without format-specific host code.
