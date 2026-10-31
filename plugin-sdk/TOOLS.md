# Tool catalog integration

Skills can discover these tools and supply style resources: [skill integration](SKILLS.md).

Behavioral requirements: [tool catalog](../requirements/tool-catalog.md),
[calendars and conferences](../requirements/meeting-planning.md).

A tool-only package declares `kind: "tools"`, `source_mode: "on_demand"` and
root-level `tools`/`file_readers`. It has no source connection, source capabilities,
configuration wizard or authentication flow. Server migration 0103 allows a null
`source_id`; the plugin identity still owns execution leases and file grants.
Installation enables these tools, and disabling the package removes them from
the catalog. See [requirements](../requirements/plugins/tool-packages.md).

A package or source capability can declare `tools` (up to 64). Each declaration
uses `tools.schema.json` and needs the existing `workflow.execute` permission.
IDs must be unique across `tools` and `workflow_components` in that scope.
Capabilities own their declarations; undeclared package tools are not inherited.
A configured source publishes each tool as `<plugin_instance_id>:<tool_id>`.

`input_schema` and `output_schema` describe JSON objects. `instructions` explain
when to use the tool, required evidence, ambiguity, error recovery, and effects.
`examples` contain an `arguments` object validated against `input_schema`.
`side_effects` and `idempotent` are execution properties, not authorization.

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
These processors have no configuration or file API. Bundle dependencies into
one entrypoint: the runtime permits loading that file, not reading other host
files or writing to disk. Sources, not processors, scan folders/download data.

The host resolves explicit `file_id` arguments (including image blocks) and
supplies `execution.binaryInputs[id] = {file, data_base64}`. Total input is
bounded to 16 MiB. No workflow envelope, project routing or source path is sent.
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

See [file requirements](../requirements/plugins/microsoft-office.md) and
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

Behavioral requirements: [RAG file tools](../requirements/rag-file-tools.md) and
[file reader declarations](../requirements/plugins/adapters-and-sources.md#декларации-чтения-файлов).

## Preview transport

Product behavior is specified in [AI-chat previews](../requirements/chat-previews.md).
A binary tool may declare `preview_format: "slides"` and
`preview_export_tool: "create_pptx"`. The latter identifies the companion assembly
tool in its own package. Both are ordinary tools selected by the chat LLM.
Readiness is interpreted from the user conversation; the host never starts
assembly in response to a preview or a UI approval control.

The handler returns raster bytes through a separate transport:

```js
return {preview_output: {format: 'slides', pages: [
  {key: 'intro', title: 'Example', notes: 'Speaker notes',
   media_type: 'image/png', data_base64: pngBytes.toString('base64')}
]}};
```

Keys match the corresponding `arguments.slides[].id`; omitted slide IDs are
assigned by the host. An optional `page` selects a single 1-based slide. The SDK
keeps `preview_output` separate from ordinary `result`; core validates and stores
the PNG and returns only metadata to the model. No SVG or HTML preview transport
is accepted. Images are delivered only within the originating chat session.

Office tools accept either full arguments or `context_id` + `context_revision`.
The host resolves the current session's [working memory](../requirements/chat-context-memory.md)
into arguments at the execution boundary, with optimistic version validation.
The processor receives the data, never an API for browsing chat memory. Declare
both alternatives in the input schema (`anyOf`). Ordinary final assembly remains
an explicit LLM tool call; only that call can produce the final file.
