# draw.io

Product behavior is specified in [requirements](../../requirements/plugins/drawio.md).
The package contains the official pinned draw.io web application, C4 layout
library, editor bridge and on-demand tool worker.

Build with Node 24: `npm ci --ignore-scripts && npm run build`, then
`python3 build_plugin.py`. Downloads occur only during the build; their SHA-256
is pinned in `upstream.json`. Runtime resources are local.

The vendored `c4-autolayout` 1.2.0 source and its checksums are recorded in
`layout/ORIGIN.md` and `layout/upstream.json`. `autolayout.mjs` adapts page selection,
mode detection, bounded options and per-page reports; `document/` keeps XML
validation and editing separate. Compression uses the same bounded Pako codec
in Node and browser workers. The build has no dependency on the source checkout.

Changes from AI tools are laid out atomically; ordinary visual edits retain their
positions. The worker can be cancelled and its result undone. Product behavior,
algorithm selection and compatibility options are defined in the requirements.

Run `npm test` after building. For browser integration, extract the package's
`dist/editor.zip` to a temporary artifact directory, set `DRAWIO_EDITOR_ASSETS`
to that directory and `EDITOR_TEST_BROWSER` to Chromium, then run
`node --test browser-check.mjs`. This exercises the opaque iframe, native Undo,
offline PNG export and API isolation. The generic server test `TestEditorBuiltPackage`
accepts `TEST_EDITOR_PACKAGE`, `TEST_EDITOR_CREATE_TOOL` and
`TEST_EDITOR_CREATE_ARGUMENTS`, with optional `TEST_EDITOR_STEPS` (an array of
`{tool, arguments}` invocations receiving the current `file_id`); it checks leased execution, revisions, real PNG
rendering and reuse by the Office package without format-specific host code.
