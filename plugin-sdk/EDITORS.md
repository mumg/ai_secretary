# Embedded editors

Mandatory authoring and acceptance rules:
[plugin requirements](../requirements/plugins/authoring.md).

Behavioral contract: [requirements](../requirements/plugins/editors-and-rendering.md).

Tool packages with `file_transport: "binary"` can declare `editors`:

```json
{
  "id": "canvas",
  "name": "Example editor",
  "extensions": [".example"],
  "media_type": "application/x-example",
  "assets": "dist/editor.zip",
  "entrypoint": "editor.html",
  "operations": ["validate", "create", "edit", "preview", "export"]
}
```

Include the assets ZIP in the package's SHA-256 map. Resources must have canonical
relative paths, regular non-executable files and no native binaries. Limits:
32 MiB compressed, 96 MiB expanded, 4096 entries, 32 MiB per entry. Up to eight
editors per package; each has unique extensions and declares `validate`.

The host uses a sandboxed iframe without `allow-same-origin`. There are no API
tokens in the frame. Resources load only from the installed package path. The
outer frame communicates using `postMessage`, channel `secretary-editor`,
`version: 1` and a host-generated `session`. Validate source and session on every
message. Host checks frame identity and opaque origin. Payloads:

- Host `load`: `data_base64`, `revision`, `filename`, optional `features.toolbar`.
- Editor `ready`, `changed` with boolean `dirty`, or `error` with `message`.
- Host `save-request`; editor `save` with `data_base64` and loaded `revision`.
- Host `saved` with new `revision` and `dirty` when edits arrived during save,
  or `error` (draft remains available). A save acknowledgement must not clear
  changes made after its snapshot.
- Editor `download`: `filename`, `media_type`, `data_base64`; host offers a file.

When `features.toolbar` is true, the editor can hide its own action row after
`ready` and publish `toolbar` messages. Each message replaces the control state:
`controls` (up to 12) and optional plain-text `status`. A control has unique
`id` (1–64 ASCII letters, digits, underscore or hyphen), `type` (`button` or
`select`), `label` (up to 200 characters), boolean `disabled`/`hidden`.
Buttons optionally provide `paths`: up to eight SVG path `d` strings, each up
to 1000 characters, drawn in a 24×24 viewBox. No HTML, script or remote icon URL
is accepted. Selects provide `options` (up to 20 `{value,label}` pairs; values
up to 100 characters) and `value` matching an option. The host sends
`toolbar-action` with the control `id` and, for selects, `value`. Validate it
against the editor's own controls and disabled/hidden state before handling it.
Publish new state when an operation starts/ends or selection changes. Keep
local controls as the fallback for hosts without this feature and standalone
rendering. Source, origin and session checks apply to these messages too.

Do not directly fetch the host API. Rendering and document logic belong in the
package. The same entrypoint exposes async
`window.SecretaryEditor.execute(operation, arguments)`. `validate` returns
canonical `data_base64`; other operations return JSON. `preview` returns `pages`
with key, position, title, media_type `image/png` and data_base64, following the
existing preview quotas. Return `{error: "safe explanation"}` on failure.

Tool workers call signed transport resource `editorExecute` with `editor_id`,
`operation`, `arguments`, `step_id`, `lease_token`. The operation must be declared
and the tool lease active. The host invokes a fresh isolated browser, limits
parallelism to two and total wait/run time to 55 seconds. Source is limited to
2 MiB in the interactive host. Renderer protocol input/output limits are 8/24 MiB.
The tool returns results through existing binary/preview output, never a local path.

`file_id` on a binary edit/layout result identifies its input revision; the host
atomically creates a new immutable file and advances the document head. A stale
input fails with 409. Interactive save uses revision and package digest, and can
create an independent copy. Links to older revisions open the current editor;
downloads retain their immutable bytes. Removing a plugin stops its editor,
but keeps source files downloadable.

Desktop packages run `editor-worker.cjs` through their bundled Electron executable.
The backend receives `SECRETARY_EDITOR_RUNTIME`; the Windows service resolves the
installed desktop executable. Server deployments use `platforms/editor-runtime`:
set `SECRETARY_EDITOR_RUNTIME` to Node, `SECRETARY_EDITOR_RUNTIME_ENTRY` to
`worker.cjs`, and `SECRETARY_EDITOR_BROWSER` to sandbox-enabled Chromium. The
Docker image includes these dependencies. Compose applies the pinned
`platforms/editor-runtime/seccomp.json` profile to permit unprivileged Chromium
namespaces. Do not disable Chromium sandboxing.
