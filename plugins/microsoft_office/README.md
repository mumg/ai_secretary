# Microsoft Office plugin

Offline Node.js tools for DOCX, XLSX and PPTX. The server must support the
file API introduced by migration 0100, the `file_readers` manifest
contract and migration 0103 for tool packages without a source (0101 adds automatic RAG extraction). No Microsoft Office installation is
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

Output: `dist/microsoft-office-1.0.2.secretary-plugin`. The archive includes the
bundled JavaScript runtime, dependency notices, SDK license, tool schemas and
the plugin icon. Its editable vector source is `assets/icon.svg`; see
`assets/NOTICE.md` for the PNG regeneration command.
It does not include npm or native executables. The installer verifies every
packaged file against the manifest. The dependency overrides in `package.json`
use patched compatible versions of image-size and uuid; round-trip tests run
against those exact versions.

Install the archive in Settings → Plugins. Its tools become available immediately;
there is no source, connection or configuration wizard. The package card provides
activation controls and **Files and folders**: grant project folders, select a
default destination and
upload input files or PNG/JPEG assets. Ask the AI chat to read an uploaded file
or create a document, workbook or presentation. The tool result supplies a
relative authenticated download URL; no file bytes enter the model context.

`tools.json` is the executable tool contract. `engine.mjs` handles Office
formats entirely in memory. `plugin.mjs` maps tool handlers to signed host file
API calls, passing the current operation's lease from the SDK. No handler
writes directly to disk or downloads images from external URLs.

The end-to-end backend test `TestOfficeBundledRuntimeThroughToolCatalog` runs
the built archive through the normal supervisor, catalog, workflow and file
API. Build the bundle first; `scripts/precommit.sh` does this automatically.

The build manifest maps DOCX/XLSX/PPTX extensions and MIME types to their
`extract_text` tool through `file_readers` (16 MiB per file). The server discovers
it without starting a process and calls it on demand when scanning connected
folders. Interactive `read_*` tools keep their pagination; `extract_text` covers
all document blocks, workbook sheets, slides and notes up to 200,000 characters.
See [RAG file tools](../../requirements/rag-file-tools.md) for scope and retries.
