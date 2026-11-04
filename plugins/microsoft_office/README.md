# Microsoft Office plugin

Offline Node.js tools for DOCX, XLSX and PPTX. The server must support the
binary transport and migration 0106 (chat working context and raster previews). No Microsoft Office installation is
needed for generation or structural reading.

Requirements: [Microsoft Office](../../requirements/plugins/microsoft-office.md).
Plugin lifecycle: [on-demand execution](../../requirements/plugins/adapters-and-sources.md#запуск-по-требованию).

## Build and test

From the repository root:

```sh
npm ci --ignore-scripts --prefix plugins/microsoft_office
npm test --prefix plugins/microsoft_office
npm run build --prefix plugins/microsoft_office
python3 plugins/microsoft_office/build_plugin.py
```

Output: `dist/microsoft-office-<version>.secretary-plugin`. The archive includes the
bundled JavaScript runtime, dependency notices, SDK license, tool schemas and
the plugin icon, an embedded WASM rasterizer and the Arimo fallback font.
The renderer runs offline from the same read-only entrypoint. Its editable icon source is `assets/icon.svg`; see
`assets/NOTICE.md` for the PNG regeneration command.
It does not include npm or native executables. The installer verifies every
packaged file against the manifest. The dependency overrides in `package.json`
use patched compatible versions of image-size and uuid; round-trip tests run
against those exact versions.

The macOS DMG packages and installs this plugin automatically alongside the
other bundled plugins. A separate archive can also be installed in Settings → Plugins.
Its tools become available immediately;
there is no source, connection, configuration wizard or file/folder settings.
The source connector owns scanning/downloading; the host supplies selected
binary inputs. Ask the AI chat to read a file or create a document, workbook or
presentation in temporary storage or an explicit project. Saved files are
listed by `core.files.list`; results have authenticated download URLs.

`tools.json` is the executable tool contract. `engine.mjs` handles Office
formats entirely in memory. `plugin.mjs` consumes `execution.binaryInputs` and
returns `binary_output` for generated documents/images. The host saves the bytes
and returns metadata. No handler accesses the filesystem or the host file API.

The end-to-end backend test `TestOfficeBundledRuntimeThroughToolCatalog` runs
the built archive through the normal supervisor, catalog, workflow and host binary
transport. Build the bundle first; `scripts/precommit.sh` does this automatically.

The build manifest maps DOCX/XLSX/PPTX extensions and MIME types to their
`extract_text` tool through `file_readers` (16 MiB per file). The server discovers
it without starting a process and calls it on demand when scanning connected
folders. Interactive `read_*` tools keep their pagination; `extract_text` covers
all document blocks, workbook sheets, slides and notes up to 200,000 characters.
See [RAG file tools](../../requirements/rag-file-tools.md) for scope and retries.
