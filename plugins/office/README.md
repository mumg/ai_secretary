# Office plugin

Offline Node.js tools for DOCX, XLSX and PPTX. The server must support the
`runtime_files` manifest field, binary transport and migration 0106 (chat working context and raster previews). No Microsoft Office installation is
needed for generation or structural reading.

Requirements: [Office](../../requirements/plugins/office.md).
Plugin lifecycle: [on-demand execution](../../requirements/plugins/adapters-and-sources.md#запуск-по-требованию).

## Build and test

From the repository root:

```sh
npm ci --ignore-scripts --prefix plugins/office
npm test --prefix plugins/office
npm run build --prefix plugins/office
python3 plugins/office/build_plugin.py
```

Output: `dist/office-<version>.secretary-plugin`. The archive includes the
bundled JavaScript runtime, hashed build provenance (`dist/build-info.json`), dependency notices, SDK license, tool schemas and
the plugin icon, separate `dist/resvg.wasm` and `dist/Arimo.ttf` resources.
The renderer runs offline with read-only access to those two declared files. Its editable icon source is `assets/icon.svg`; see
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
and returns metadata. Document conversion uses supplied bytes; raster rendering
reads only the two declared package resources, without the host file API.

The end-to-end backend test `TestOfficeBundledRuntimeThroughToolCatalog` runs
the built archive through the normal supervisor, catalog, workflow and host binary
transport. Build the bundle first; `scripts/precommit.sh` does this automatically.

The build manifest maps DOCX/XLSX/PPTX extensions and MIME types to their
`extract_text` tool through `file_readers` (16 MiB per file). The server discovers
it without starting a process and calls it on demand when scanning connected
folders. Interactive `read_*` tools keep their pagination; `extract_text` covers
all document blocks, workbook sheets, slides and notes up to 200,000 characters.
See [RAG file tools](../../requirements/rag-file-tools.md) for scope and retries.

## Dependency inspection

The Node 24 bundle imports only ExcelJS's in-memory Workbook. ExcelJS and
PptxGenJS ZIP operations use `zip-archive.mjs`, a bounded compatibility adapter
over the pinned fflate dependency. `zip-archive.cjs` supplies the CommonJS
constructor required by ExcelJS. The build alias is shared with the vendor
interoperability tests; the esbuild input graph rejects JSZip, unused streaming
readers/writers, unzipper, Bluebird and the legacy setimmediate polyfill.
JSZip remains in the upstream npm dependency graph and is used as an independent
compatibility reader/writer in tests; it is not shipped as executable plugin code.
A source tripwire rejects direct `eval` and `new Function` calls. It is not a
complete JavaScript security analysis: for example, upstream global-object
fallbacks remain unreachable under Node 24 and are not rewritten.

`dist/build-info.json` records every included source hash and the binary resource
hashes without machine-specific paths. For functional validation with dynamic
string compilation disabled, use:

```sh
NODE_OPTIONS=--disallow-code-generation-from-strings npm test --prefix plugins/office
```

Dependency advisory and registry signature checks can be repeated with
`npm audit --omit=dev --prefix plugins/office` and
`npm audit signatures --prefix plugins/office`. These checks do not establish an
antivirus verdict; record the exact scanned archive SHA-256 and vendor report.

The 2026-11-06 OpenTIP scan of 1.0.17 still detects the archive. See the
[investigation and verification record](../../docs/security/office-antivirus-2026-11-06.md).
Do not treat the dependency cleanup as a confirmed antivirus fix.

Version 1.0.19 also replaces the ZIP engine and separates the renderer resources.
Its full package passes the local Kaspersky scan and OpenTIP reports Clean,
with 1.0.18 still detected in the local control run. Exact hashes, test results and deployment limits are in
the investigation record. This version needs the matching `runtime_files`
server support; it is not a standalone update for older servers.
