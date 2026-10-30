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

## Files managed by the host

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
idempotent, and uses `files.read` plus `workflow.execute`. Its output schema must
require `text` (string, at most 200,000 characters) and `truncated` (boolean).
Additional fields are allowed by its own schema. Calling it with only `file_id`
must cover the whole document within the output limit; interactive paginated
readers should remain separate tools.

For example: `{ "text": "Extracted document text", "truncated": false }`.
Use `execution.stepId` and `execution.leaseToken` with `files:read` as above.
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
