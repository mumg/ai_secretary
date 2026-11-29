# Tool catalog integration

Before implementing a tool, follow the mandatory
[plugin authoring and acceptance requirements](../requirements/plugins/authoring.md).
The requirements distinguish handler output, resource transport and the
host-generated result; these are separate contracts.

Packages can provide [embedded editors and browser rendering](EDITORS.md).

Tools participating in the system artifact executor declare optional
`artifact_io` metadata, validated by [tools.schema.json](tools.schema.json).
It describes `operation`, `input_kind`, `input_media_types`, the file ID
`input_parameter` (file ID or source text input), `output_kind`, `output_media_type`, and
`updates_input`. `input_kind: "text"` binds the saved file's complete UTF-8
source to the declared string parameter; existing `file` and `value` bindings
retain their contracts. Optional `output_readable` and `output_language` declare
file outputs suitable for a literal text preview. `input_readable` restricts a
fallback consumer to such declared formats. Compatible graphical rendering takes
priority over text preview and download. Optional `result_schema` validates the actual handler result
before the executor advances. A failed result validation enters the ordinary
repair path with the saved inputs and diagnostics. Semantic discovery ranks candidates before these compatibility
checks. Handler arguments and transport retain their existing schemas.
Behavior and compatibility requirements are in
[tool packages](../requirements/plugins/tool-packages.md#описание-операций-над-артефактами).

Skills can discover these tools and supply style resources: [skill integration](SKILLS.md).

Behavioral requirements: [tool catalog](../requirements/chat/tool-catalog.md),
[calendars and conferences](../requirements/communications/meeting-planning.md).

A tool-only package declares `kind: "tools"`, `source_mode: "on_demand"` and
root-level `tools`/`file_readers`. It has no source connection, source capabilities,
configuration wizard or authentication flow. Server migration 0103 allows a null
`source_id`; the plugin identity still owns execution leases and file grants.
Installation enables these tools, and uninstalling the package removes them from
the catalog. See [requirements](../requirements/plugins/tool-packages.md).

The optional root `runtime_files` array lists exact, SHA-256-covered package
members needed at execution time, for example `["dist/renderer.wasm", "dist/font.ttf"]`.
The binary supervisor passes separate Node read permissions for these files.
Resolve them relative to the bundled entrypoint, not the host working directory.
The contract and restrictions are described under
[package runtime resources](../requirements/plugins/tool-packages.md#ресурсы-исполнения-пакета).

A package or source capability can declare `tools` (up to 64). Each declaration
uses `tools.schema.json` and needs the existing `workflow.execute` permission.
IDs must be unique across `tools` and `workflow_components` in that scope.
Capabilities own their declarations; undeclared package tools are not inherited.
A configured source publishes each tool as `<plugin_instance_id>:<tool_id>`.

`input_schema` and `output_schema` describe JSON objects. `instructions` explain
when to use the tool, required evidence, ambiguity, error recovery, and effects.
`examples` contain an `arguments` object validated against `input_schema`.

`requires_inspection: {tool_id, data_fields}` optionally names a companion
read-only, idempotent tool returning `ok: boolean`. Before dispatch, the host
requires a completed positive inspection for the same named input fields,
package digest and context ID/revision. `tool_id` is local to the package or
source capability; all `data_fields` must exist in both input schemas. Keep
presentation-specific fields and inspector names in the plugin declaration.
Apply `context_patch` through the inspector, then call the consumer with its
returned revision. See the [behavioral contract](../requirements/chat/tool-catalog.md#предварительная-инспекция-результата).
`side_effects` and `idempotent` are execution properties, not authorization.
Authorization is a chat context flag: `requires_permission` names the flag a
tool needs (`send_mail`, `calendar_write`, `task_write`, `memory_write`,
`app_admin`, `external_write`) or `none`. The flag is set only by the goal
review from the user's own words; the host checks it before every call and
refuses the call, naming the tool and flag, when it is missing. Without the
field a binary file tool needs none and any other effect needs
`external_write`. Requirements:
[ai_chat_rework.md](../requirements/archive/ai_chat_rework.md).

A tool is automatically a workflow component with the same ID and version.
Its arguments are node parameters, its result is `context.tool_result`, and it
has one continuation output. Workflow expressions such as
`=context.review_answer.values.0.calendar_id` are resolved before invocation and
validated against the input schema. The result must match `output_schema`;
plugins cannot change other envelope fields.

Use `runToolWorker` from `tools.mjs` in the plugin entrypoint, alongside source
synchronization. Supply the normal signed transport configuration and handlers:

```js
void runToolWorker({
  transport: { baseUrl, pluginId, secret },
  handlers: {
    lookup: async (arguments_, { operationId, signal }) => {
      return { status: 'available', value: await lookup(arguments_.key, signal) };
    },
  },
  signal,
  onError: () => log('Tool execution failed'),
});
```

`operationId` is stable across delivery recovery. Use it for provider idempotency
or a persistent local receipt. A handler error is conservatively reported as an
unknown outcome unless `error.outcomeUnknown=false` explicitly proves that no
external action was attempted. Never retry writes after a lost response. The SDK
retries completion of the same result, without rerunning its handler. Plugins
must not log arguments, results, tokens, or private source content.

The protocol is the existing signed `workflow:component-claim` and
`workflow:component-complete`. This lets direct LLM calls and saved workflows use
the same leases, audit, cancellation, and outcome reconciliation. Interactive
execution frames do not create saved definitions or enable automations.

Core catalog endpoints: `GET /api/v1/tools`, `GET /api/v1/tools/search?q=...`.
Search combines exact/lexical matching with embedding cosine similarity when
available. Index cache keys include the current embedding profile and full
contract digest; disabled sources are filtered before retrieval.

## Binary processors (Office)

Declare `file_transport: "binary"`, `kind: "tools"` and only `workflow.execute`.
These processors have no source configuration. New processors declare
`workspace_files: true`. The host provides a persistent private directory per
installation, copies selected inputs into a call directory, and supplies their
paths through `execution.workspace`. The plugin may read and write its own
workspace and cache, including with streams. It cannot access other plugin
directories or core storage. The host-provided `execution.workspace.scopeDirectory`
is shared by calls in the same chat session, MCP workspace, or root workflow.
Sources, not processors, scan external folders.

The host resolves explicit `file_id` arguments (including image blocks).
`execution.workspace.input(id)` supplies metadata and a path to a private copy;
`readStream(id)` reads incrementally. `writeOutput(stream)` returns `file_output`
with a relative path. The core copies and hashes the output before issuing
its own file ID. Files support up to 2 GiB without JSON/base64 inflation.
Legacy processors continue receiving `execution.binaryInputs[id] = {file, data_base64}`
for small inputs. No workflow envelope, project routing or source path is sent.
A read handler returns `{text, truncated}` or its declared structured result.
For generation declare `binary_output: true`, `side_effects: true`,
`idempotent: true` and return:

```js
return {format: 'docx', binary_output: {data_base64: bytes.toString('base64')}};
```

The SDK separates bytes from the ordinary result. The host validates the lease
and saves bytes using the original `filename`, `destination` and `project_id`
arguments, which the plugin cannot override. Default destination is temporary.
Only file metadata and a download URL reach the workflow/model. Replayed
completion must contain identical bytes; deleted files cannot be resurrected.
`core.files.list` exposes saved files without starting the plugin.

Source connectors call `documents:extract` with `{filename, data_base64}`.
The host selects a binary reader and returns 202 `{pending:true, request_id}`.
SDK `documentExtract` polls with `{request_id}` until 200 `{text,truncated}`,
without retransmitting bytes. Failed conversion is 502. Requests are scoped to
the originating connector, expire after 15 minutes and share the folder input
budget. Connectors then sync text with their own source identity. Migration
0104 adds the durable source conversion queue.

## Legacy files API


A tool handler receives `{operationId, stepId, leaseToken, signal}`. The latter
lease fields can be passed to `createSignedTransport` resources `filesList`,
`filesRead`, and `filesWrite` as `{step_id, lease_token, ...}`. The installation
needs `files.read` or `files.write` respectively. Read/list require an active
operation as well; writing additionally requires a side-effecting tool.

- `filesList`: optional `offset`; returns `items`, `next_offset`, `storage`
  (granted project IDs/names and default project) and, if present, the current
  operation's `operation_file` receipt.
- `filesRead`: `file_id`; returns metadata and `data_base64` for the plugin.
  Do not forward base64 to the model; return structured content or metadata.
- `filesWrite`: `filename`, `data_base64`, optional `destination` (`temporary`
  or `project`) and `project_id`. Without destination the host applies the
  configured default. Returns metadata including `id` and `download_url`.

A repeated write for the same step returns the existing receipt. Check
`operation_file` before regenerating output. Deleted receipts cannot be reused
to recreate files. Paths are never accepted; temporary files and project
folders are owned by the host, outside the read-only plugin sandbox.

See [file requirements](../requirements/plugins/office.md) and
[the OpenAPI contract](../backend/internal/contracts/plugin-openapi.json).

## Declaring file readers

Add optional `file_readers` alongside `tools` in the package manifest or source
capability. The OpenAPI schema is `PluginFileReader`:

```json
{
  "file_readers": [{
    "tool_id": "extract_text",
    "extensions": [".docx"],
    "mime_types": ["application/vnd.openxmlformats-officedocument.wordprocessingml.document"],
    "max_file_bytes": 16777216
  }]
}
```

The referenced tool accepts `{ "file_id": "<host UUID>" }`, is read-only and
idempotent, and uses `workflow.execute` (legacy readers also require `files.read`). Its output schema must
require `text` (string, at most 200,000 characters) and `truncated` (boolean).
Additional fields are allowed by its own schema. Calling it with only `file_id`
must cover the whole document within the output limit; interactive paginated
readers should remain separate tools.

For example: `{ "text": "Extracted document text", "truncated": false }`.
Binary readers use `execution.binaryInputs[file_id]`; legacy readers use
`execution.stepId` and `execution.leaseToken` with `files:read` as above.
RAG input IDs are transient: they work only inside the assigned reader run and
are not returned by `files:list`. Never cache them for later tool calls.

`GET /api/v1/admin/plugins` exposes declarations in `file_readers` (and under
`source_capabilities` for a template). `GET /api/v1/tools` and tool search expose
`file_reader` only on the corresponding available reader; `tool_id` there is
qualified as `<plugin_instance_id>:<tool_id>`. Consumers can inspect these fields
without starting a process. Connected-folder scans select eligible readers by
extension, known MIME type, size and project grants. The host queues a durable
workflow and starts the plugin on demand. Extraction failures are retried up to
three attempts; a manual folder scan resets failed attempts. Input bytes are
released after completion/failure; the indexed document records the tool ID,
package digest and file hash. If no eligible reader exists, the built-in parser
remains available for its supported formats.

Behavioral requirements: [RAG file tools](../requirements/knowledge/rag-file-tools.md) and
[file reader declarations](../requirements/plugins/adapters-and-sources.md#декларации-чтения-файлов).

## Preview transport

Input validation can throw `ToolInputError` exported by `tools.mjs` with a
bounded message safe for the caller, including an offending field path and
the correction needed. The worker sends that diagnostic as a failed operation
with `outcome_unknown: false`. Do not include secrets or source contents.
Unexpected exceptions keep the generic execution error; their messages are
not automatically exposed to the model or logs.

Product behavior is specified in [AI-chat previews](../requirements/chat/chat-previews.md).
A binary tool declares `preview_format: "pages"`. Its source input is opaque to
core: it may be diagram text, image references, a document model or other JSON.
The optional `preview_export_tool` names a companion binary export tool in the
same package. A standalone image renderer does not need a separate export tool.
Both preview and export remain ordinary LLM-selected tools.

```js
return {preview_output: {format: 'pages', pages: [
  {key: 'example', position: 0, title: 'Example', notes: '',
   media_type: 'image/png', data_base64: pngBytes.toString('base64')}
]}};
```

Keys and zero-based positions must be unique in the result. The renderer owns
source validation and any page-selection parameters. Core checks raster bytes
and transport metadata, stores the images in the originating chat and exposes
only metadata to the model. SVG and HTML are not executable preview payloads.
The tool's `output_schema` validates its ordinary result metadata before any
image is persisted. Core then supplies its own artifact descriptor (`id`,
`session_id`, `pages`, authenticated image and download URLs); that descriptor
does not have to match the plugin's raw metadata schema. Each page exposes a
core-owned `file_id` that another tool can receive through ordinary file transport.
The old source-coupled `preview_format: "slides"` protocol remains compatible
for older packages; new renderers use `pages`.

Tools may opt into `context_id` + `context_revision` in their input schema. The
host resolves the current session's [working data](../requirements/chat/chat-context-memory.md)
at the execution boundary; its JSON structure remains the provider's contract.
The processor receives data rather than access to chat memory. Additional declared
input fields may supply options absent from the working value; to override an
existing field, its schema property must declare `x-context-override: true`. Core
does not maintain a format-specific list of option names. A compound
`context_patch` is schema-checked and committed before dispatch. Provider-side
content validation can still fail; that failure must not be reported as a
created file or image. A real export remains an explicit tool call when needed.

Workspace ownership and reference-aware cleanup: [requirements](../requirements/plugins/file-workspaces.md).

A read-only tool with a context-reference input can declare
`context_patch_output: "automatic_patch"`. That declared output property must
be an array of JSON Patch operations. The host applies it to the leased working
record, validates the resulting input, and returns its actual `context_ref`.
Return the normalized document and an explanation of automatic adjustments as
ordinary declared output fields so the model can inspect and save inline results.
Behavior, retries and conflicts: [catalog requirements](../requirements/chat/tool-catalog.md#предварительная-инспекция-результата).

### Explicit file inputs and connector notifications

A `files.read` tool may read a host file explicitly passed in its leased
operation's `file_id` parameters. `files:read` still requires `step_id` and
`lease_token`; other files remain subject to normal ownership and grants.
The inline input limit is 16 MiB. No local paths or storage credentials are exposed.

A source capability with `notifications.write` can use the signed transport
resource `notificationsPublish` (`notifications:publish`). Send `stream_key`,
`external_id`, `title`, `body`, and an HTTPS `source_url`. The server creates a
completed, unread chat notification without starting an LLM or workflow. Repeating
an external ID with the same content returns the original receipt; changed content
with that ID returns 409. Deleting the chat preserves receipts. Use stable source
change IDs and plain text; treat external content as untrusted data.

Behavioral requirements: [Jira notifications](../requirements/plugins/jira.md).
